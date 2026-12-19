//go:build ui

package main

import "github.com/zzy68789/FinSight-Agent/go/web"

func init() { assets = web.Static() }
