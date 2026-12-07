package main

import (
	"ryoku/oni/wire"
)

const gateUsage = "gate status | on | off | providers | routes | clients | usage | test [model]"

func gateVerb(c *cli, args []string) error {
	if len(args) == 0 {
		return usagef(gateUsage, "Name a gate verb.")
	}
	verb, rest := args[0], args[1:]
	if verb == "test" {
		if len(rest) > 1 {
			return usagef(gateUsage, "Name at most one model.")
		}
		var test wire.GateTestArgs
		if len(rest) == 1 {
			test.Model = rest[0]
		}
		return show[wire.GateTestResult](c, wire.SideAdmin, wire.OpGateTest, test)
	}
	if err := noArgs(rest, gateUsage); err != nil {
		return err
	}
	switch verb {
	case "status":
		return show[wire.GateStatus](c, wire.SideAdmin, wire.OpGateStatus, wire.Empty{})
	case "on", "off":
		on := verb == "on"
		return show[wire.GateStatus](c, wire.SideAdmin, wire.OpGateSet, wire.GateSetArgs{On: &on})
	case "providers":
		return show[wire.GateProvidersResult](c, wire.SideAdmin, wire.OpGateProviders, wire.Empty{})
	case "routes":
		return show[wire.GateRoutesResult](c, wire.SideAdmin, wire.OpGateRoutes, wire.Empty{})
	case "clients":
		return show[wire.GateClientsResult](c, wire.SideAdmin, wire.OpGateClients, wire.Empty{})
	case "usage":
		return show[wire.GateUsageResult](c, wire.SideAdmin, wire.OpGateUsage, wire.GateUsageArgs{})
	}
	return usagef(gateUsage, "%q is not a gate verb.", verb)
}
