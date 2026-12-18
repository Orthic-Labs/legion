#!/bin/sh
exec sh "$(dirname -- "$0")/../lg-hook" muse post_tool "$@"
