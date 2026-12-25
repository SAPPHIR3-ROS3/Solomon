//go:build !darwin

package portrelay

type lanGuard struct{}

func (s *Server) releaseLAN() bool { return true }
