package vaultsvc

import "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault/proxyca"

func defaultTrust() TrustStore { return proxyca.Store{} }
