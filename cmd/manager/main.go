/*
Copyright 2019 The KubeMacPool Authors.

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

package main

import (
	"flag"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/pkg/errors"
	"github.com/qinqon/kube-admission-webhook/pkg/certificate"

	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client/config"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	ctrlmanager "sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/manager/signals"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/k8snetworkplumbingwg/kubemacpool/pkg/manager"
	"github.com/k8snetworkplumbingwg/kubemacpool/pkg/names"
	poolmanager "github.com/k8snetworkplumbingwg/kubemacpool/pkg/pool-manager"
	kmptls "github.com/k8snetworkplumbingwg/kubemacpool/pkg/tls"
)

func loadMacAddressFromEnvVar(envName string) (net.HardwareAddr, error) {
	if value, ok := os.LookupEnv(envName); ok {
		poolRange, err := net.ParseMAC(value)
		if err != nil {
			return nil, err
		}

		return poolRange, nil
	}

	return nil, fmt.Errorf("Environment variable %s don't exist", envName)
}

func main() {
	_, ok := os.LookupEnv("RUN_CERT_MANAGER")
	if ok {
		runCertManager()
	} else {
		runKubemacpoolManager()
	}
}

func runCertManager() {

	var logType string

	flag.StringVar(&logType, "v", "production", "Log type (debug/production).")
	flag.Parse()

	ctrl.SetLogger(zap.New(zap.UseDevMode(logType != "production")))

	log := ctrl.Log.WithName("runCertManager")

	podNamespace, ok := os.LookupEnv("POD_NAMESPACE")
	if !ok {
		log.Error(nil, "Failed to load pod namespace from environment variable")
		os.Exit(1)
	}

	mgrOptions := ctrlmanager.Options{
		Metrics: metricsserver.Options{
			BindAddress: "0", // disable metrics
		},
		Cache: cache.Options{
			DefaultNamespaces: map[string]cache.Config{
				podNamespace: {}, // cache only the secrets from kubemacpool namespace
			},
		},
	}

	mgr, err := ctrlmanager.New(config.GetConfigOrDie(), mgrOptions)
	if err != nil {
		log.Error(err, "unable to start manager")
		os.Exit(1)
	}

	caRotateInterval, err := lookupEnvAsDuration("CA_ROTATE_INTERVAL")
	if err != nil {
		log.Error(err, "Failed retrieving ca rotate interval")
		os.Exit(1)
	}

	caOverlapInterval, err := lookupEnvAsDuration("CA_OVERLAP_INTERVAL")
	if err != nil {
		log.Error(err, "Failed retrieving ca overlap interval")
		os.Exit(1)
	}

	certRotateInterval, err := lookupEnvAsDuration("CERT_ROTATE_INTERVAL")
	if err != nil {
		log.Error(err, "Failed retrieving cert rotate interval")
		os.Exit(1)
	}
	certOverlapInterval, err := lookupEnvAsDuration("CERT_OVERLAP_INTERVAL")
	if err != nil {
		log.Error(err, "Failed retrieving cert rotate interval")
		os.Exit(1)
	}

	certOptions := &certificate.Options{
		Namespace:           podNamespace,
		WebhookName:         names.MUTATE_WEBHOOK_CONFIG,
		WebhookType:         certificate.MutatingWebhook,
		CARotateInterval:    caRotateInterval,
		CAOverlapInterval:   caOverlapInterval,
		CertRotateInterval:  certRotateInterval,
		CertOverlapInterval: certOverlapInterval,
		ExtraLabels:         names.IncludeRelationshipLabels(nil),
	}

	certManager, err := certificate.NewManager(mgr.GetClient(), certOptions)
	if err != nil {
		log.Error(err, "unable to create cert-manager", "controller", "cert-manager")
		os.Exit(1)
	}

	err = certManager.Add(mgr)
	if err != nil {
		log.Error(err, "unable to add cert-manager to controller-runtime manager", "controller", "cert-manager")
		os.Exit(1)
	}

	log.Info("starting manager")
	if err := mgr.Start(signals.SetupSignalHandler()); err != nil {
		log.Error(err, "problem running manager")
		os.Exit(1)
	}

}

func runKubemacpoolManager() {
	var logType, metricsAddr string
	var waitingTime int
	var tlsMinVersion, tlsCiphers, tlsGroups string
	var podCollisionMode, vmiCollisionMode string

	flag.StringVar(&podCollisionMode, names.POD_COLLISION_OPT_MODE_ARG, "opt-out", "Pod collision detection namespace mode (opt-in/opt-out).")
	flag.StringVar(&vmiCollisionMode, names.VMI_COLLISION_OPT_MODE_ARG, "opt-out", "VMI collision detection namespace mode (opt-in/opt-out).")
	flag.StringVar(&metricsAddr, "metrics-addr", ":8443", "The address the metric endpoint binds to.")
	flag.StringVar(&logType, "v", "production", "Log type (debug/production).")
	flag.IntVar(&waitingTime, names.WAIT_TIME_ARG, 600, "waiting time to release the mac if object was not created")
	flag.StringVar(&tlsMinVersion, "tls-min-version", "VersionTLS13", "Minimum TLS version. "+
		"Supported values are Go crypto/tls package constants names (e.g. VersionTLS13), please see "+
		"https://pkg.go.dev/crypto/tls#pkg-constants.")
	flag.StringVar(&tlsCiphers, "tls-cipher-suites", "", "Comma-separated list of TLS cipher suite names. "+
		"Supported values are Go crypto/tls package constants names (e.g. TLS_AES_128_GCM_SHA256), please see "+
		"https://pkg.go.dev/crypto/tls#pkg-constants. "+
		"When 'tls-min-version' is 'VersionTLS13', cipher suites are selected by the runtime.")
	flag.StringVar(&tlsGroups, "tls-group-preferences", "", "Comma-separated list of TLS group names (key exchange mechanism). "+
		"Supported values are Go crypto/tls package constants names (e.g. CurveP256) "+
		"please see https://pkg.go.dev/crypto/tls#CurveID`, "+
		"When unset or given unknown values, TLS groups are selected by the runtime.")
	flag.Parse()

	ctrl.SetLogger(zap.New(zap.UseDevMode(logType != "production")))

	log := ctrl.Log.WithName("runKubemacpoolManager")

	podCollisionOptMode, err := parseCollisionOptMode(podCollisionMode)
	if err != nil {
		log.Error(err, "Invalid "+names.POD_COLLISION_OPT_MODE_ARG)
		os.Exit(1)
	}
	vmiCollisionOptMode, err := parseCollisionOptMode(vmiCollisionMode)
	if err != nil {
		log.Error(err, "Invalid "+names.VMI_COLLISION_OPT_MODE_ARG)
		os.Exit(1)
	}

	podNamespace, ok := os.LookupEnv("POD_NAMESPACE")
	if !ok {
		log.Error(nil, "Failed to load pod namespace from environment variable")
		os.Exit(1)
	}

	podName, ok := os.LookupEnv("POD_NAME")
	if !ok {
		log.Error(nil, "Failed to load pod name from environment variable")
		os.Exit(1)
	}

	rangeStart, err := loadMacAddressFromEnvVar(poolmanager.RangeStartEnv)
	if err != nil {
		log.Error(err, "Failed to load mac address from environment variable")
		os.Exit(1)
	}

	rangeEnd, err := loadMacAddressFromEnvVar(poolmanager.RangeEndEnv)
	if err != nil {
		log.Error(err, "Failed to load mac address from environment variable")
		os.Exit(1)
	}

	tlsConfig, err := kmptls.NewConfig(tlsMinVersion, tlsCiphers, tlsGroups)
	if err != nil {
		log.Error(err, "Failed to create TLS config")
		os.Exit(1)
	}

	kubemacpoolManager := manager.NewKubeMacPoolManager(podNamespace, podName, metricsAddr, waitingTime,
		podCollisionOptMode, vmiCollisionOptMode, *tlsConfig)

	err = kubemacpoolManager.Run(rangeStart, rangeEnd)
	if err != nil {
		log.Error(err, "Failed to run the kubemacpool manager")
		os.Exit(1)
	}
}

func parseCollisionOptMode(value string) (poolmanager.OptMode, error) {
	switch value {
	case "opt-in":
		return poolmanager.OptInMode, nil
	case "opt-out":
		return poolmanager.OptOutMode, nil
	default:
		return "", fmt.Errorf("invalid collision opt-mode %q: expected opt-in or opt-out", value)
	}
}

func lookupEnvAsDuration(varName string) (time.Duration, error) {
	duration := time.Duration(0)
	varValue, ok := os.LookupEnv(varName)
	if !ok {
		return duration, errors.Errorf("Failed to load %s from environment", varName)
	}

	duration, err := time.ParseDuration(varValue)
	if err != nil {
		return duration, errors.Wrapf(err, "Failed to convert %s value to time.Duration", varName)
	}
	return duration, nil
}
