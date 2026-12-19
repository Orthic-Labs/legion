#!/bin/sh
exec sh "$(dirname -- "$0")/../legion-hook" muse prompt "$@"
