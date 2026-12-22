# Hook removal: review sheet, 22 December 2026

The code for owner decisions L6 to L9 (contract C04 22D). Branch `fix/audit-1.0.19`, for review.

## State of the checks

A file cannot name the commit that contains it, so the results (Mac, Dell, CI, independent review, hook times) are in the pull request, each with its commit.

## Size

Against `main`, the whole branch: Go code 1,553 lines added, 6,027 removed; Go tests about 1,200 added, 3,550 removed.

## What Legion does now

| Moment | Before | Now |
| --- | --- | --- |
| Shell command | Refused builds, pushes, deletes, links, secrets in commits and runs after a failure | Refuses only a command that writes Legion's own state or policy (the frozen-path records at the repository root included), loosens its policy or skips its git hooks |
| Each message | Worked out a fingerprint of the working tree, a task and its lifecycle | One `git status`; no task, no lifecycle |
| Edit | Raised the task's depth, moved its lifecycle | Protects Legion's state, frozen files, tests and worker scope |
| End of turn | Rungs, criteria, lifecycle, churn, supervision, install read-back | Reopens once for a weakened test, changed quality gate, added suppression or a change outside the freeze or lane; the rest are notes |
| Hook out of time | Refused the command | An ordinary edit goes on and says its checks did not run; an edit to a protected file is refused; a request it could not read is reported as not checked |
| Git push | Silent when the repository has no gate step list | Says whether the commit passed or was not checked |
| `legion doctor` | Named 6 settings that do nothing | Names all 27, and a test compares the list with the code |

`TestHooksDecideNoShellCommand` fails if a hook ever refuses or asks about a listed command (rm, force push, cargo, publish and others) again.

## Choices to look at

These follow from the decisions but are an agent's reading, not Adrian's words.

1. `gate.rules` in a repository's `.legion/config.json` no longer do anything. Move any you rely on to `settings.json` or `config.toml`. `legion doctor` names each file. Which repositories have such rules was not checked: the installed hook refuses reading those files.
2. An unfinished supervised dispatch, and an install with no read-back, are notes. They reopened the turn before.
3. The loop guard still ends a run after the same failure has repeated many times. It refuses no command.
4. `legion verify` itself reopens a failed or blocked task once a check passes or fails, because no hook does that any more.
5. `legion guard careful on` only records a word. It decided nothing in 1.0.18 either, although its help said so.
6. `legion task intent`, `legion task after-failure` and the approval queue still exist but no hook reads them. They can go in a later change.

7. A shell command that writes `.env`, a key file or a file listed as frozen is no longer refused; the edit guard still protects them on edits. The list itself, its authorisations and its lock are protected in both. Your host settings decide the shell side.
8. A program in another language (`python -c`, a script fed to `node`) is not read, and a path held in a variable is not worked out, so one that writes Legion's state that way is not refused. The shell protection stops a mistaken command, not a program.
9. A session is held to a lane only when it has one: `legion guard lane`, `LEGION_LANE_SCOPE`, or the task scope of a `LEGION_WORKER`.
10. `generate-adapters --library skill-library` pins the lock to this repository's library. It also set the plugin version to the library's own 1.0.1; that is fixed, with a test.

11. A merge during a turn: the files it brought in are not held against the lane, a fast-forward included. Git's log of HEAD tells them from what this session committed.
12. Grok shows nothing with an allowed call, so "its checks did not run" reaches only its hook log.

## Still to do before a release

1. Sections 8 and 9 of `ARCHITECTURE.md` keep the old text under a note that C04 22D governs.

## Removed tests

131 test functions, by file, counted by name between `main` and this branch. Most tested a rule that is gone. Where a test also covered something that stays, it was rewritten under a new name; 38 names are new.

- `internal/evidence/evidence_test.go`: `TestRelevantEdit`, `TestInvalidateOnEdit`
- `internal/hookcli/cognition_journey_test.go`: `TestFailingSubmissionIsRecordedAsFailed`
- `internal/hookcli/completion_invariant_test.go`: `TestStopNamesAnUnprovenCriterionWhenTheRungIsGreen`, `TestStopNamesAFailedCriterionOfAnR0OnlyTask`, `TestStopIsQuietWhenEachCriterionHasItsOwnPass`, `TestStopDoesNotTrustACompleteStateWithoutCriterionProof`
- `internal/hookcli/followup_journey_test.go`: `TestFollowUpOfACriterionCheckIsTiedToItsTask`, `TestFollowUpOfACriterionIsProvenOnlyByItsOwnPass`, `TestFollowUpOfACriterionWhoseTaskIsDeletedIsGone`
- `internal/hookcli/supervision_test.go`: `TestInstalledHostRequiresDispatchReceipt`
- `internal/hooks/classify_op_test.go`: `TestClassifyOperationFailureClasses`, `TestClassifyOperationBuildWinsOverCompoundClassA`, `TestClassifyOperationWrappedBuildKeepsArguments`, `TestHeredocDataIsNotACommand`, `TestShellWrapperRetainsExecutableArguments`, `TestShellCandidatesMatchSplitWordsBoundaries`, `TestBuildCandidatesMaskQuotedDataAndKeepParameters`, `TestDestructiveRuleStillAppliesToWholeText`, `TestShellCandidatesStripAttachedRedirectsAndNestedWrappers`, `TestShellCandidatesPreserveParameterExpansion`, `TestCommandCandidateIncompleteParameter`
- `internal/hooks/gate_edit_test.go`: `TestEditGuardRaisesDepthOnCriticalPath`, `TestCriticalEditGlobs`
- `internal/hooks/gate_exec_review_test.go`: `TestGateReadsDeletesBehindWrappersAndRemoteShells`, `TestGateRepositoryRulesReadExecutableText`, `TestGateReadsPythonOnStandardInput`, `TestGateDownloadIntoInterpreterThatReadsItsStdin`
- `internal/hooks/gate_exec_test.go`: `TestGateTellsPipedDataFromPipedCode`, `TestGateDeniesDestructiveTargetsWhateverTheQuoting`, `TestGateResolvesTheHomeDirectory`, `TestGateClassifiesDestructiveOperationsByTheirWords`, `TestGateReadsCallSitesInInlinePrograms`, `TestSecretScanStillReadsStagedEnvTemplates`, `TestInvalidRepositoryRuleIsWarnedAndBuiltinsStayActive`, `TestInvalidRuleInTheUserLayerIsNamedWithItsFile`
- `internal/hooks/gate_ladder_test.go`: `TestPushWithoutAStoredGateBuildIsRefused`, `TestPushGoesOnAStoredPassAndWhenTheGateCannotAnswer`, `TestPushPolicyExemptions`, `TestPushPolicyNeedsNothingWhenNothingIsUnpushedOrOnlyIgnoredPathsChange`, `TestPushPolicyCIQualificationAsksOnlyForThePreflight`, `TestShellPushRuleLeavesThePushToGitsOwnHookWhenItIsLegions`, `TestShellPushReportsRefsItCannotJudge`, `TestConfigDoesNotUncheckAnExplicitPush`, `TestShellPushChecksEveryRefItNames`, `TestShellPushWithoutAGateIsVisiblyUnchecked`, `TestNumstatLinesAndPolicyPhrase`, `TestPushIsJudgedInTheCheckoutItActsOn`
- `internal/hooks/gate_rules_shortname_windows_test.go`: `TestSecretScanFollowsACdByTheCheckoutsShortName`
- `internal/hooks/gate_rules_test.go`: `TestGateFrozenPathNamesTheOwnersRecord` (now `TestAFrozenPathIsProtectedOnEditsNotInTheShell`), `TestGateDeniesCatastrophicCommandsWithPolicyReason`, `TestGateDeniesHiddenExecution`, `TestGateDeniesLinks`, `TestGateRepositoryRules`, `TestGateForcePushRules`, `TestGoQAProblemFollowsG20`, `TestGateBuildAdmissionWithOwnerLegion`, `TestGateBuildAdmissionFollowsTheOwner`, `TestGateNeverAsksForGitOperations`, `TestGateSecretScanOnCommit`, `TestGateSecretScanCoversOnlyWhatTheCommitAdds`, `TestSecretInDiffIgnoresRemovedAndHeaderLines`, `TestPushTargetAndGitParts`, `TestSecretScanReadsTheCheckoutTheCommitActsOn`
- `internal/hooks/host_io_test.go`: `TestRunHostRendersCancellationDenial`
- `internal/hooks/live_ci_repeat_test.go`: `TestCIRepeatOneFailureAllowsRetry`, `TestCIRepeatTwoMatchingFailuresStopRetryAndSayWhy`, `TestCIRepeatOneRunRecordedTwiceCountsOnce`, `TestCIRepeatDifferentSignaturesDoNotStop`, `TestCISignatureNormalisation`, `TestCIRepeatKeysAcrossTasks`, `TestCIRepeatMatchingLocalEvidenceUnlocks`, `TestCIRepeatChangedEvidenceUnlocksOnlyWithAnExplanation`, `TestCIRepeatRunHintNarrowsOnlyWhenItMapsToATarget`, `TestCIRepeatParsesLGCIOutput`, `TestLiveRunHaltRecordsCIFailuresFromLGCIAndStops`, `TestLiveRunHaltCIStopKeepsTheApprovalRequirement`, `TestCIRepeatParsesLegionCIOutputAndRecordsItsFailures`
- `internal/hooks/live_ci_target_test.go`: `TestLiveCITargetReadsTheRepoAndTheExpectedSha`, `TestTargetedDispatchIsKeyedToTheRepoAndShaNotTheCheckout`
- `internal/hooks/live_install_test.go`: `TestInstallWithNoReadBackReopens`
- `internal/hooks/live_loop_concurrency_test.go`: `TestRouterGlobCacheIsSafeUnderConcurrentUse`
- `internal/hooks/live_loop_guard_test.go`: `TestLiveLoopGuardDoesNotCountInterruptedExpectedOrPendingFailures`, `TestLiveLoopGuardPendingAndInfrastructureRuns`
- `internal/hooks/live_prompt_test.go`: `TestLivePromptFingerprintStableAndOrderIndependent`
- `internal/hooks/live_reopen_test.go`: `TestEditReopensAnImplementedTask`, `TestEditLeavesTheTaskAloneWhenNothingRelevantChanged`
- `internal/hooks/live_run_halt_test.go`: `TestLiveRunHaltIgnoresNonSubmission`, `TestLiveRunHaltDeniesSubmissionWithoutDatabase`, `TestSubmissionKindMatchesTheReference`, `TestLiveRunResultBindsUnboundSubmission`, `TestLiveRunResultRejectsMalformedOrAmbiguousSubmission`, `TestLiveRunResultRejectsStaleTree`, `TestLiveRunResultPreservesRefusalSemantics`
- `internal/hooks/live_run_project_test.go` (`TestDriveCD…` is now `TestDriveCDKeepsWindowsSeparators`): `TestLiveRunProjectFollowsACdIntoALinkedWorktree`, `TestDriveCDKeepsWindowsSeparatorsWithoutChangingShellEscapes`, `TestLiveRunUsesTheStoreOfTheRepositoryTheCommandRunsIn`, `TestARunInAnotherRepositoryFindsItsIntentInTheRealStore`
- `internal/hooks/live_shell_gate_test.go`: `TestLiveShellGateAllowsClassAAndGoVet`, `TestLiveShellGateRefusesCatastrophicCommand`, `TestLiveShellGateRunsGoDirectly`, `TestLiveShellGateDoesNotLetGoHideARustBuild`, `TestLiveShellGateRefusesGoThroughAnotherProgram`
- `internal/hooks/meta_churn_test.go`: `TestMetaChurnWarnsOnlyAbove300LinesOutsideTheScope`, `TestMetaChurnLeavesOutGeneratedFiles`, `TestMetaChurnLeavesOutEditsThatPredateTheTask`, `TestMetaChurnCountsCommitsSinceFreshEvidence`, `TestMetaChurnFreshEvidenceResetsTheLineCount`, `TestMetaChurnIsSilentWhenTheTaskCannotBeMeasured`, `TestStopChecksCarryMetaChurnAsAWarningThatNeverBlocks`
- `internal/hooks/push_slow_gate_test.go`: `TestASlowGateEndsAsAVisibleNotCheckedThroughTheHostEntry`
- `internal/host/projection_*_test.go`: 18 tests of `clientProjections`, which made `legion setup status` contradict itself (audit fault 4) and are removed with that code: `TestDecodeProjectionLedgerAndCompareFiles`, `TestDecodeProjectionLedgerFailsClosed`, `TestDevelopmentProjectionRejectsGlobalRoots`, `TestInspectPiProjectionBindsOwnershipScopeAndGeneration`, `TestInstalledProjectionInputsKeepSharedSkillAliasesOffPluginHosts`, `TestInstalledProjectionInputsMapsAllClients`, `TestInstalledProjectionInputsRejectsDevelopmentExecutable`, `TestProjectionLedgerRejectsAmbiguousAuthority`, `TestProjectionRegistrationAbsentDevinRequiresALegionHook`, `TestProjectionRegistrationAbsentReadsTheNativeClaudePluginRecord`, `TestProjectionRegistrationAbsentReadsTheNativeCodexPluginRecord`, `TestProjectionRegistrationAgreesWithTheHostProbe`, `TestProjectionReleaseRefusesEscapingCurrentBeforeReadingManifest`, `TestProjectionSourceAliasesAndDigest`, `TestProjectionSourceDevinPrefixesSubtrees`, `TestProjectionSourceRejectsSymlink`, `TestValidateProjectionInputInstalledStableBinding`, `TestValidateProjectionInputOrigins`
- `internal/lgtask/doctor_rules_test.go`: `TestDoctorReportsAnInvalidGateRulePattern`
- `internal/lgtask/meta_churn_criteria_test.go`: `TestTaskNewRecordsTheTreeAndHeadItStartedFrom`

## Tests that stayed with a changed expectation

- `internal/hooks/host_io_test.go` and `live_shell_gate_test.go`: a hook out of time refuses `.env`, no longer an ordinary file.
- `internal/hookcli/main_test.go`, `payload_project_test.go` and `coderight_stdin_test.go`: they used a refused build or delete as the sample refusal; they now use `legion guard unfreeze`, and `main_test.go` also checks that the old samples go through.
- `internal/lgtask/delivery_test.go`: a push of a built commit says it passed; it was silent.
- `internal/gatetools/contracts_test.go` and the stop fixture: `designer` takes the place of the removed `named_skill`.
