package jobs

import "app/actions"

var All = []any{
	actions.RunDeployment{},
	actions.RunBackup{},
	actions.RestoreBackup{},
	actions.BootstrapServer{},
	actions.RunScheduledTask{},
	actions.InstallProxy{},
}
