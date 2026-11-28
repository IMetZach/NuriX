// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package command

import libcommand "github.com/IMetZach/LibNuri/command"

// Command is the shared palette action from LibNuri.
type Command = libcommand.Command

// Registry is the shared palette registry from LibNuri.
type Registry = libcommand.Registry

// NewRegistry creates an empty registry.
func NewRegistry() *Registry { return libcommand.NewRegistry() }
