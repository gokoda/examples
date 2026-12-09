//go:build integration

// Package e2e runs the three services in-process against real Postgres,
// Redis, Pulsar or NATS, and Elasticsearch and takes one pay run from
// hiring to search, once on each broker, and once more with the services
// finding each other through etcd instead of by address.
package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/gokoda/core/gokoda"

	"github.com/gokoda/examples/bank"
	"github.com/gokoda/examples/payroll"
	"github.com/gokoda/examples/search"
	searchapp "github.com/gokoda/examples/search/app"
)

type container struct {
	req          testcontainers.ContainerRequest
	port, scheme string
	addr         *string
}

// brokers are the message brokers the services can run on, and the
// environment that points them at one.
var brokers = map[string]struct {
	req    testcontainers.ContainerRequest
	port   string
	scheme string
	env    func(addr string) map[string]string
}{
	"pulsar": {
		testcontainers.ContainerRequest{
			Image: "apachepulsar/pulsar:5.0.0", ExposedPorts: []string{"6650/tcp", "8080/tcp"},
			Cmd:        []string{"sh", "-c", "bin/apply-config-from-env.py conf/standalone.conf && exec bin/pulsar standalone -nfw -nss"},
			Env:        map[string]string{"PULSAR_PREFIX_allowAutoTopicCreation": "true"},
			WaitingFor: wait.ForHTTP("/admin/v2/namespaces/public/default").WithPort("8080/tcp").WithStartupTimeout(3 * time.Minute),
		}, "6650/tcp", "pulsar://",
		func(addr string) map[string]string { return map[string]string{"BROKER": "pulsar", "PULSAR_URL": addr} },
	},
	"nats": {
		testcontainers.ContainerRequest{
			Image: "nats:2.12-alpine", ExposedPorts: []string{"4222/tcp"}, Cmd: []string{"-js"},
			WaitingFor: wait.ForLog("Server is ready").WithStartupTimeout(time.Minute),
		}, "4222/tcp", "nats://",
		func(addr string) map[string]string { return map[string]string{"BROKER": "nats", "NATS_URL": addr} },
	},
}

// startInfra starts the containers in parallel: four, and etcd when
// withEtcd is set.
func startInfra(t *testing.T, brokerName string, withEtcd bool) (pg, rdb, broker, elastic, etcd string) {
	b := brokers[brokerName]
	ctx := context.Background()
	cs := []container{
		{testcontainers.ContainerRequest{
			Image: "postgres:17-alpine", ExposedPorts: []string{"5432/tcp"},
			Env:        map[string]string{"POSTGRES_USER": "payroll", "POSTGRES_PASSWORD": "payroll", "POSTGRES_DB": "payroll"},
			WaitingFor: wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(time.Minute),
		}, "5432/tcp", "", &pg},
		{testcontainers.ContainerRequest{
			Image: "redis:7-alpine", ExposedPorts: []string{"6379/tcp"},
			WaitingFor: wait.ForLog("Ready to accept connections").WithStartupTimeout(time.Minute),
		}, "6379/tcp", "", &rdb},
		{b.req, b.port, b.scheme, &broker},
		{testcontainers.ContainerRequest{
			Image: "docker.elastic.co/elasticsearch/elasticsearch:8.12.2", ExposedPorts: []string{"9200/tcp"},
			// CI disks are often past Elasticsearch's disk watermarks, which
			// leaves new indexes unallocated (red) unless the check is off.
			Env: map[string]string{"discovery.type": "single-node", "xpack.security.enabled": "false", "ES_JAVA_OPTS": "-Xms512m -Xmx512m",
				"cluster.routing.allocation.disk.threshold_enabled": "false"},
			WaitingFor: wait.ForHTTP("/_cluster/health?wait_for_status=yellow").WithPort("9200/tcp").WithStartupTimeout(3 * time.Minute),
		}, "9200/tcp", "http://", &elastic},
	}
	if withEtcd {
		cs = append(cs, container{testcontainers.ContainerRequest{
			Image: "quay.io/coreos/etcd:v3.6.5", ExposedPorts: []string{"2379/tcp"},
			Cmd:        []string{"etcd", "--listen-client-urls", "http://0.0.0.0:2379", "--advertise-client-urls", "http://0.0.0.0:2379"},
			WaitingFor: wait.ForLog("ready to serve client requests").WithStartupTimeout(time.Minute),
		}, "2379/tcp", "", &etcd})
	}
	var wg sync.WaitGroup
	errs := make([]error, len(cs))
	for i, c := range cs {
		wg.Go(func() {
			ctr, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{ContainerRequest: c.req, Started: true})
			if err != nil {
				errs[i] = fmt.Errorf("%s: %w", c.req.Image, err)
				return
			}
			t.Cleanup(func() { _ = ctr.Terminate(context.Background()) })
			host, _ := ctr.Host(ctx)
			port, _ := ctr.MappedPort(ctx, c.port)
			*c.addr = c.scheme + host + ":" + port.Port()
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	return
}

func freeAddr(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// build assembles a service with the given environment. The services read
// the same fixed variable names, so each is built with its own settings
// before any of them runs.
func build(t *testing.T, svc *gokoda.Service, env map[string]string) *gokoda.Service {
	t.Helper()
	for k, v := range env {
		t.Setenv(k, v)
	}
	if _, err := svc.Build(context.Background()); err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestPayRunFromHireToSearch(t *testing.T)       { payRunFromHireToSearch(t, "pulsar", false) }
func TestPayRunFromHireToSearchOnNATS(t *testing.T) { payRunFromHireToSearch(t, "nats", false) }

// TestPayRunFromHireToSearchWithDiscovery has the servers register in etcd
// and search and payroll call payroll and the bank by service name.
func TestPayRunFromHireToSearchWithDiscovery(t *testing.T) { payRunFromHireToSearch(t, "nats", true) }

func payRunFromHireToSearch(t *testing.T, brokerName string, discovery bool) {
	pg, rdb, broker, elastic, etcd := startInfra(t, brokerName, discovery)
	brokerEnv := brokers[brokerName].env(broker)
	t.Setenv("LOG_LEVEL", "warn")
	bankAddr, payrollHTTP, payrollGRPC, searchHTTP := freeAddr(t), freeAddr(t), freeAddr(t), freeAddr(t)
	bankURL, payrollTarget := "http://"+bankAddr, payrollGRPC
	if discovery {
		maps.Copy(brokerEnv, map[string]string{"DISCOVERY": "etcd", "ETCD_ENDPOINTS": etcd})
		bankURL, payrollTarget = "discovery://bank", "discovery:///payroll"
	}

	services := []*gokoda.Service{
		build(t, bank.Service(), with(brokerEnv, map[string]string{"HTTP_SERVER_ADDR": bankAddr, "REDIS_ADDRS": rdb, "REDIS_KEY_PREFIX": "bank:"})),
		build(t, payroll.Service(), with(brokerEnv, map[string]string{
			"HTTP_SERVER_ADDR": payrollHTTP, "GRPC_SERVER_ADDR": payrollGRPC,
			"POSTGRES_URL":     "postgres://payroll:payroll@" + pg + "/payroll?sslmode=disable",
			"REDIS_KEY_PREFIX": "payroll:", "BANK_HTTP_BASE_URL": bankURL,
			"PAYROLL_TAX_PERCENT": "15", "PAYROLL_PAYOUT_EVERY": "500ms",
		})),
		build(t, search.Service(), with(brokerEnv, map[string]string{
			"HTTP_SERVER_ADDR": searchHTTP, "ES_ADDRESSES": elastic, "ES_REQUEST_TIMEOUT": "60s", "PAYROLL_GRPC_TARGET": payrollTarget,
		})),
	}
	ctx, cancel := context.WithCancel(context.Background())
	var running sync.WaitGroup
	for _, svc := range services {
		running.Go(func() {
			if err := svc.Run(ctx); err != nil {
				t.Errorf("service stopped with %v", err)
				cancel()
			}
		})
	}
	t.Cleanup(func() { cancel(); running.Wait() }) // cancel first, so a failure can't hang the test

	payrollURL, searchURL := "http://"+payrollHTTP, "http://"+searchHTTP
	ready := func() bool { return status(payrollURL+"/readyz") == 200 && status(searchURL+"/readyz") == 200 }
	if !within(2*time.Minute, ready) {
		t.Fatalf("not ready:\npayroll %s\nsearch %s", body(payrollURL+"/readyz"), body(searchURL+"/readyz"))
	}

	post(t, payrollURL+"/employees", `{"name":"Ada Lovelace","email":"ada@example.com","salary":"2500.00","currency":"SLE","bank_account":"ACC-1"}`, 201, nil)
	post(t, payrollURL+"/employees", `{"name":"Bo Kamara","email":"bo@example.com","salary":"1000.00","currency":"SLE","bank_account":"ACC-2"}`, 201, nil)
	var payRun struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Total  struct {
			Value int64 `json:"value"`
		} `json:"total"`
	}
	post(t, payrollURL+"/payruns", `{"period":"2026-12"}`, 201, &payRun, "Idempotency-Key", "dec-1")
	if payRun.Total.Value != 2_975_00 {
		t.Errorf("total = %d, want 2975.00 net after 15%% tax", payRun.Total.Value)
	}
	var again struct {
		ID string `json:"id"`
	}
	post(t, payrollURL+"/payruns", `{"period":"2026-12"}`, 201, &again, "Idempotency-Key", "dec-1")
	if again.ID != payRun.ID {
		t.Errorf("a retry with the same key must return the same pay run: %s vs %s", again.ID, payRun.ID)
	}
	post(t, payrollURL+"/payruns/"+payRun.ID+"/approve", `{"approved_by":"cfo"}`, 200, nil)

	eventually(t, 30*time.Second, func() bool {
		get(t, payrollURL+"/payruns/"+payRun.ID, &payRun)
		return payRun.Status == "paid"
	})

	var page searchapp.Page
	eventually(t, time.Minute, func() bool {
		get(t, searchURL+"/payslips?period=2026-12&status=paid", &page)
		return page.Total == 2
	})
	for _, slip := range page.Items {
		if slip.TransferID == "" || slip.PayRunID != payRun.ID {
			t.Errorf("indexed payslip = %+v", slip)
		}
	}
	get(t, searchURL+"/payslips?q=lovelace", &page)
	if page.Total != 1 || page.Items[0].EmployeeName != "Ada Lovelace" || page.Items[0].Net != 2_125_00 {
		t.Errorf("search by name = %+v", page)
	}
}

// with merges environments.
func with(a, b map[string]string) map[string]string {
	out := maps.Clone(a)
	maps.Copy(out, b)
	return out
}

func eventually(t *testing.T, d time.Duration, ok func() bool) {
	t.Helper()
	if !within(d, ok) {
		t.Fatalf("condition not met within %s", d)
	}
}

func within(d time.Duration, ok func() bool) bool {
	for deadline := time.Now().Add(d); !ok(); time.Sleep(250 * time.Millisecond) {
		if time.Now().After(deadline) {
			return false
		}
	}
	return true
}

func body(url string) string {
	res, err := http.Get(url)
	if err != nil {
		return err.Error()
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return string(b)
}

func status(url string) int {
	res, err := http.Get(url)
	if err != nil {
		return 0
	}
	res.Body.Close()
	return res.StatusCode
}

func get(t *testing.T, url string, out any) {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	_ = json.NewDecoder(res.Body).Decode(out)
}

func post(t *testing.T, url, body string, want int, out any, headers ...string) {
	t.Helper()
	req, _ := http.NewRequest("POST", url, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var raw json.RawMessage
	_ = json.NewDecoder(res.Body).Decode(&raw)
	if res.StatusCode != want {
		t.Fatalf("POST %s = %d %s", url, res.StatusCode, raw)
	}
	if out != nil {
		_ = json.Unmarshal(raw, out)
	}
}
