package vaultsvc

import "solomon/internal/vault/proxyca"

func defaultTrust() TrustStore { return proxyca.Store{} }
