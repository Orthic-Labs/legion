# Browser automation

For web-only products, use the repository's declared Go HTTP and browser journeys. Drive required browser interactions through the declared `right-ctl` browser surface. Assert observable responses and rendered state, then verify the owned browser and server have stopped.

Desktop and Tauri journeys use the private dev entry and `right-ctl` through the external Go harness. An unmigrated or unqualified route is blocked. A dev server or browser mock cannot prove desktop behavior.
