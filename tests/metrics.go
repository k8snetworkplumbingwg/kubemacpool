/*
Copyright 2025 The KubeMacPool Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package tests

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	. "github.com/onsi/gomega"

	promApi "github.com/prometheus/client_golang/api"
	promApiv1 "github.com/prometheus/client_golang/api/prometheus/v1"
	promConfig "github.com/prometheus/common/config"
	authenticationv1 "k8s.io/api/authentication/v1"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"

	"github.com/k8snetworkplumbingwg/kubemacpool/pkg/names"
	"github.com/k8snetworkplumbingwg/kubemacpool/tests/kubectl"
)

const (
	macCollisionMetric            = "kmp_mac_collisions"
	prometheusMonitoringNamespace = "monitoring"
)

func getMetrics(token string) (string, error) {
	podList, err := getManagerPods()
	if err != nil {
		return "", err
	}

	bearer := "Authorization: Bearer " + token
	stdout, _, err := kubectl.Kubectl("exec", "-n", managerNamespace, podList.Items[0].Name, "--",
		"curl", "-s", "-k", "--header", bearer, "https://127.0.0.1:8443/metrics")

	return stdout, err
}

func getManagerPods() (*v1.PodList, error) {
	deployment, err := testClient.K8sClient.AppsV1().Deployments(managerNamespace).Get(
		context.Background(), names.MANAGER_DEPLOYMENT, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}

	labelSelector := labels.Set(deployment.Spec.Selector.MatchLabels).String()
	podList, err := testClient.K8sClient.CoreV1().Pods(managerNamespace).List(context.Background(),
		metav1.ListOptions{LabelSelector: labelSelector})
	if err != nil {
		return nil, err
	}

	return podList, err
}

func findMetric(metrics, expectedMetric string) string {
	for _, line := range strings.Split(metrics, "\n") {
		if strings.HasPrefix(line, expectedMetric+" ") {
			return line
		}
	}

	return ""
}

func findMetricWithMAC(metrics, metricName, mac string) string {
	prefix := fmt.Sprintf(`%s{mac=%q}`, metricName, strings.ToLower(mac))
	for _, line := range strings.Split(metrics, "\n") {
		if strings.HasPrefix(line, prefix) {
			return line
		}
	}
	return ""
}

// getMACCollisionCount returns the collision count for a specific MAC address.
// Returns 0 if the MAC is not found in the metrics (no collision).
func getMACCollisionCount(mac string) (int, error) {
	token, stderr, err := getPrometheusToken()
	if err != nil {
		return 0, fmt.Errorf("failed to get prometheus token: %s: %w", stderr, err)
	}

	metrics, err := getMetrics(token)
	if err != nil {
		return 0, fmt.Errorf("failed to get metrics: %w", err)
	}

	line := findMetricWithMAC(metrics, macCollisionMetric, mac)
	if line == "" {
		return 0, nil // MAC not found means no collision tracked
	}

	// Parse value from line like: kmp_mac_collisions{mac="aa:bb:cc:dd:ee:ff"} 2
	const expectedParts = 2
	parts := strings.Split(line, "} ")
	if len(parts) != expectedParts {
		return 0, fmt.Errorf("unexpected metric format: %s", line)
	}

	count, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, fmt.Errorf("failed to parse metric value: %w", err)
	}

	return count, nil
}

func getPrometheusToken() (token, stderr string, err error) {
	const (
		prometheusPod = "prometheus-k8s-0"
		container     = "prometheus"
		tokenPath     = "/var/run/secrets/kubernetes.io/serviceaccount/token" // #nosec G101 --
		// Standard Kubernetes service account token path, not hardcoded credentials
	)

	return kubectl.Kubectl("exec", "-n", prometheusMonitoringNamespace, prometheusPod, "-c", container, "--", "cat", tokenPath)
}

// PromClient wraps the Prometheus API client for querying alerts
type PromClient struct {
	client     promApiv1.API
	sourcePort int
	namespace  string
}

// NewPromClient creates a new Prometheus client with port forwarding
func NewPromClient(sourcePort int, monitoringNs string) *PromClient {
	prometheusClient := &PromClient{
		sourcePort: sourcePort,
		namespace:  monitoringNs,
	}

	prometheusClient.client = initializePromClient(prometheusClient.getPrometheusURL(), prometheusClient.getAuthorizationTokenForPrometheus())

	return prometheusClient
}

func (p *PromClient) getPrometheusURL() string {
	return fmt.Sprintf("http://localhost:%d", p.sourcePort)
}

func (p *PromClient) getAuthorizationTokenForPrometheus() string {
	const tokenTimeout = 10 * time.Second
	var token string
	Eventually(func() bool {
		treq, err := testClient.K8sClient.CoreV1().ServiceAccounts(p.namespace).CreateToken(
			context.Background(),
			"prometheus-k8s",
			&authenticationv1.TokenRequest{
				Spec: authenticationv1.TokenRequestSpec{
					// Avoid specifying any audiences so that the token will be
					// issued for the default audience of the issuer.
				},
			},
			metav1.CreateOptions{},
		)
		if err != nil {
			return false
		}
		token = treq.Status.Token
		return true
	}, tokenTimeout, time.Second).Should(BeTrue())
	return token
}

func initializePromClient(prometheusURL, token string) promApiv1.API {
	defaultRoundTripper := promApi.DefaultRoundTripper
	tripper := defaultRoundTripper.(*http.Transport)
	tripper.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} // #nosec G402 -- test code

	c, err := promApi.NewClient(promApi.Config{
		Address:      prometheusURL,
		RoundTripper: promConfig.NewAuthorizationCredentialsRoundTripper("Bearer", promConfig.NewInlineSecret(token), defaultRoundTripper),
	})
	Expect(err).ToNot(HaveOccurred())

	return promApiv1.NewAPI(c)
}

// getAlertByName returns the alert with the given name, or nil if not found
func (p *PromClient) getAlertByName(alertName string) (*promApiv1.Alert, error) {
	alerts, err := p.client.Alerts(context.Background())
	if err != nil {
		return nil, err
	}

	for _, alert := range alerts.Alerts {
		if string(alert.Labels["alertname"]) == alertName {
			return &alert, nil
		}
	}
	return nil, nil
}

// IsAlertFiring returns true if the alert is firing, false otherwise.
// Returns false on connection errors to allow Eventually to retry.
func (p *PromClient) IsAlertFiring(alertName string) bool {
	alert, err := p.getAlertByName(alertName)
	if err != nil {
		return false
	}
	return alert != nil && alert.State == promApiv1.AlertStateFiring
}

// patchPrometheusForKubemacpool patches the Prometheus instance to include kubemacpool PrometheusRules and ServiceMonitors,
// then restarts the Prometheus pod to pick up the new configuration and RBAC permissions.
func patchPrometheusForKubemacpool() error {
	// Patch ruleSelector to load our PrometheusRule
	_, stderr, err := kubectl.Kubectl("patch", "prometheus", "k8s", "-n", prometheusMonitoringNamespace, "--type=json", "-p",
		`[{"op": "replace", "path": "/spec/ruleSelector", "value":{"matchLabels": {"prometheus.kubemacpool.io": "true"}}}]`)
	if err != nil {
		return fmt.Errorf("failed to patch ruleSelector: %s: %w", stderr, err)
	}

	// Patch serviceMonitorSelector to scrape our metrics
	_, stderr, err = kubectl.Kubectl("patch", "prometheus", "k8s", "-n", prometheusMonitoringNamespace, "--type=json", "-p",
		`[{"op": "replace", "path": "/spec/serviceMonitorSelector", "value":{"matchLabels": {"prometheus.kubemacpool.io": "true"}}}]`)
	if err != nil {
		return fmt.Errorf("failed to patch serviceMonitorSelector: %s: %w", stderr, err)
	}

	// Restart Prometheus to pick up new configuration and RBAC permissions
	_, stderr, err = kubectl.Kubectl("rollout", "restart", "statefulset/prometheus-k8s", "-n", prometheusMonitoringNamespace)
	if err != nil {
		return fmt.Errorf("failed to rollout prometheus: %s: %w", stderr, err)
	}

	_, stderr, err = kubectl.Kubectl("rollout", "status", "statefulset/prometheus-k8s", "-n", prometheusMonitoringNamespace, "--timeout=120s")
	if err != nil {
		return fmt.Errorf("failed to wait for prometheus rollout: %s: %w", stderr, err)
	}

	return nil
}
