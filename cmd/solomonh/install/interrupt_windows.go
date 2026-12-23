package install

// removeOnInterrupt: on Windows the authorization is a dialog, not a prompt in
// this terminal.
func removeOnInterrupt(string) (stop func()) { return func() {} }
