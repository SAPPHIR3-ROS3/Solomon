package commands

import (
	connectcmd "solomon/internal/agent/commands/connect"
	"solomon/internal/config"
)

func Connect(d Deps) error {
	return connectcmd.Run(connectDeps(d))
}

func connectDeps(d Deps) connectcmd.Deps {
	return connectcmd.Deps{
		Ctx:        d.Ctx,
		Out:        d.Out,
		Stdin:      d.Stdin,
		ReadLine:   d.ReadLine,
		ReadSecret: d.ReadSecret,
		Cfg:        d.Cfg,
		SaveCfg:    d.SaveCfg,
		SaveProvider: func(provider config.Provider) error {
			latest, err := config.UpdateProvider(provider)
			if err == nil {
				*d.Cfg = *latest
			}
			return err
		},
		ApplyCurrentModel: d.ApplyCurrentModel,
		Model:             d.Model,
		Provider:          d.Provider,
	}
}
