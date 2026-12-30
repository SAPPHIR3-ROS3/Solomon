package commands

import "errors"

func Password(d Deps) error {
	if d.AnswerSecret == nil {
		return errors.New("/password needs an interactive terminal")
	}
	d.AnswerSecret()
	return nil
}
