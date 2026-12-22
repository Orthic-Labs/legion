# Hook removal: review sheet, 22 December 2026

The code for owner decisions L6 to L9 (contract C04 22D). Branch `fix/audit-1.0.19`, for review.

## State of the checks

| Check | Result |
| --- | --- |
| Go type-check of all 49 packages, tests included, for macOS and Windows | pass, with a scratch checker that reads the source and builds no Legion program |
| Gate preflight, build and tests on the Mac | see the pull request: the push needs the stored pass of its commit |
| Tests on the Dell | not run |
| Hook speed on the Dell | not run |
| Independent review | not run |

## Size

Go code: 361 lines added, 4,144 removed. Go tests: 341 added, 2,987 removed.

## What Legion does now

| Moment | Before | Now |
| --- | --- | --- |
| Shell command | Refused builds, pushes, deletes, links, secrets in commits and runs after a failure | Refuses only a command that writes Legion's own state, loosens its policy or skips its git hooks |
| Each message | Worked out a fingerprint of the working tree, a task and its lifecycle | One `git status`; no task, no lifecycle |
| Edit | Raised the task's depth, moved its lifecycle | Protects Legion's state, frozen files, tests and worker scope |
| End of turn | Rungs, criteria, lifecycle, churn, supervision, install read-back | Reopens once for a weakened test, changed quality gate, added suppression or a change outside the freeze or lane; the rest are notes |
| Hook out of time | Refused the command | Says its checks did not run; refuses only an edit |

`TestHooksDecideNoShellCommand` fails if a hook ever refuses or asks about a listed command (rm, force push, cargo, publish and others) again.

## Choices to look at

These follow from the decisions but are an agent's reading, not Adrian's words.

1. `gate.rules` in a repository's `.legion/config.json` no longer do anything. Move any you rely on to `settings.json` or `config.toml`. `legion doctor` names each file. Which repositories have such rules was not checked: the installed hook refuses reading those files.
2. An unfinished supervised dispatch, and an install with no read-back, are notes. They reopened the turn before.
3. The loop guard still ends a run after the same failure has repeated many times. It refuses no command.
4. `legion verify` itself reopens a failed or blocked task once a check passes or fails, because no hook does that any more.
5. `legion guard careful on` only records a word. It decided nothing in 1.0.18 either, although its help said so.
6. `legion task intent`, `legion task after-failure` and the approval queue still exist but no hook reads them. They can go in a later change.

7. A shell command that writes `.env`, a key file or a frozen path is no longer refused; the edit guard still protects them on edits. Your host settings decide the shell side.

## Still to do before a release

1. The Dell run under 3 minutes; independent review.
2. Sections 8 and 9 of `ARCHITECTURE.md` keep the old text under a note that C04 22D governs.

## Removed tests

112 test functions, by file. Most tested a rule that is gone. Where a test also covered something that stays, it was rewritten under a new name; 15 are new or renamed.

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
- `internal/hooks/live_run_project_test.go`: `TestLiveRunProjectFollowsACdIntoALinkedWorktree`, `TestDriveCDKeepsWindowsSeparatorsWithoutChangingShellEscapes`, `TestLiveRunUsesTheStoreOfTheRepositoryTheCommandRunsIn`, `TestARunInAnotherRepositoryFindsItsIntentInTheRealStore`
- `internal/hooks/live_shell_gate_test.go`: `TestLiveShellGateAllowsClassAAndGoVet`, `TestLiveShellGateRefusesCatastrophicCommand`, `TestLiveShellGateRunsGoDirectly`, `TestLiveShellGateDoesNotLetGoHideARustBuild`, `TestLiveShellGateRefusesGoThroughAnotherProgram`
- `internal/hooks/meta_churn_test.go`: `TestMetaChurnWarnsOnlyAbove300LinesOutsideTheScope`, `TestMetaChurnLeavesOutGeneratedFiles`, `TestMetaChurnLeavesOutEditsThatPredateTheTask`, `TestMetaChurnCountsCommitsSinceFreshEvidence`, `TestMetaChurnFreshEvidenceResetsTheLineCount`, `TestMetaChurnIsSilentWhenTheTaskCannotBeMeasured`, `TestStopChecksCarryMetaChurnAsAWarningThatNeverBlocks`
- `internal/hooks/push_slow_gate_test.go`: `TestASlowGateEndsAsAVisibleNotCheckedThroughTheHostEntry`
- `internal/lgtask/doctor_rules_test.go`: `TestDoctorReportsAnInvalidGateRulePattern`
- `internal/lgtask/meta_churn_criteria_test.go`: `TestTaskNewRecordsTheTreeAndHeadItStartedFrom`
