package webadmin

import "go.uber.org/fx"

var Module = fx.Module("web-admin", fx.Invoke(RegisterStatic))
