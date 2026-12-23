package vaultsvc

import "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/proxyca"

func defaultTrust() TrustStore { return proxyca.Store{} }
