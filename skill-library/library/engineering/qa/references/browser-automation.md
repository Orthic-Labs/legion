# Browser automation

For web-only products, use the repository's declared Go HTTP and browser journeys. Drive required browser interactions through the declared `right-ctl` browser surface. Assert observable responses and rendered state, then verify the owned browser and server have stopped.

Desktop and Tauri journeys use the private dev entry and `right-ctl` through the declared stored Go journey runner, with exact Gate records and receipt verification in `manual.md`. A real test profile and isolated fixture are mandatory under OD-54 before any journey, including web or read-only behavior. An unmigrated, invalid or unqualified route is blocked. A dev server, browser mock or installed app cannot substitute for missing private dev proof.
