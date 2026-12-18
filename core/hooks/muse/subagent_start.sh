#!/bin/sh
exec sh "$(dirname -- "$0")/../lg-hook" muse subagent_start "$@"
