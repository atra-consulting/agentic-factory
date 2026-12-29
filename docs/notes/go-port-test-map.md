# Go Port Test Map

**History.** Written while the Python core existed. It was removed on 2026-12-29 (ADR-0059), so paths under `factory/` and `tests/*.py` are gone.

Every Python test and its Go twin, or the reason it has none. Ticket #42, plan groups 1 to 3.

## Outside-In Tests

Both sets live in `tests/blackbox/`. The Go tests run the same cases against the built program.

The Python helpers `harness.py`, `fake_api.py`, `fake_github.py`, `jobfiles.py`, `repos.py`, `probe.py`, `probe_guard.py`, `probe_connect.py` and `launch_py.py` have no tests of their own. `harness_test.go`, `fakes_test.go`, `jobfiles_test.go`, `repos_test.go` and `cmd/factory-probe` replace them.

### `test_version.py`

Go: `version_usage_test.go`.

| Python | Go |
|---|---|
| `VersionTest.test_version` | `TestVersion` |

### `test_usage.py`

Go: `version_usage_test.go`.

| Python | Go |
|---|---|
| `UsageTest.test_usage_errors_exit_1_not_2` | `TestUsageErrorsExit1Not2` |
| `UsageTest.test_not_built_command_exits_1` | `TestNotBuiltCommandExits1` |
| `UsageTest.test_option_forms` | `TestOptionForms` |
| `UsageTest.test_help_exits_0` | `TestHelpExits0` |
| `UsageTest.test_not_built_needs_init` | `TestNotBuiltNeedsInit` |

### `test_config.py`

Go: `config_test.go`.

| Python | Go |
|---|---|
| `ConfigTest.test_validate_ok` | `TestConfigValidateOK` |
| `ConfigTest.test_validate_names_the_key_path` | `TestConfigValidateNamesTheKeyPath` |
| `ConfigTest.test_validate_json` | `TestConfigValidateJSON` |
| `ConfigTest.test_missing_config` | `TestConfigMissing` |
| `ConfigTest.test_duplicate_key` | `TestConfigDuplicateKey` |
| `ConfigTest.test_show_json` | `TestConfigShowJSON` |

### `test_config_rules.py`

Go: `config_test.go`.

| Python | Go |
|---|---|
| `ConfigRulesTest.test_cases` | `TestConfigRuleCases` |
| `ConfigRulesTest.test_json_escapes_non_ascii` | `TestConfigValidateJSONEscapesNonASCII` |
| `ConfigRulesTest.test_definition_of_done_files` | `TestConfigDefinitionOfDoneFiles` |

### `test_config_show.py`

Go: `config_test.go`.

| Python | Go |
|---|---|
| `ConfigShowTest.test_output` | `TestConfigShowOutput` |
| `ConfigShowTest.test_repo_text_is_escaped` | `TestConfigShowEscapesRepoText` |
| `ConfigShowTest.test_a_duplicate_lone_surrogate_key_is_escaped` | `TestConfigShowEscapesADuplicateLoneSurrogateKey` |
| `ConfigShowTest.test_broken_json_says_where` | `TestConfigShowSaysWhereJSONIsBroken` |
| `ConfigShowTest.test_numbers` | `TestConfigShowNumbers` |
| `ConfigShowTest.test_effective_needs_an_object` | `TestConfigShowEffectiveNeedsAnObject` |

### `test_formats.py`

Go: `formats_test.go`.

| Python | Go |
|---|---|
| `FormatsTest.test_markers` | `TestFormats` |
| `FormatsTest.test_run_files` | `TestFormats` |
| `FormatsTest.test_paths_and_dod` | `TestFormats` |

### `test_connections.py`

Go: `connections_test.go`.

| Python | Go |
|---|---|
| `ClientTest.test_refuses_a_base_or_a_token` | `TestClientRefusesABaseOrAToken` |
| `ClientTest.test_headers` | `TestClientHeaders` |
| `ClientTest.test_params_and_body_encoding` | `TestClientParamsAndBodyEncoding` |
| `ClientTest.test_a_path_must_start_with_one_slash` | `TestClientAPathMustStartWithOneSlash` |
| `ClientTest.test_statuses` | `TestClientStatuses` |
| `ClientTest.test_error_detail_is_short_one_line_and_redacted` | `TestClientErrorDetailIsShortOneLineAndRedacted` |
| `ClientTest.test_server_error_retried` | `TestClientServerErrorRetried` |
| `ClientTest.test_server_error_gives_up` | `TestClientServerErrorGivesUp` |
| `ClientTest.test_post_is_not_sent_twice_after_a_server_error` | `TestClientPostIsNotSentTwiceAfterAServerError` |
| `ClientTest.test_post_is_retried_after_429` | `TestClientPostIsRetriedAfter429` |
| `ClientTest.test_waits_from_headers` | `TestClientWaitsFromHeaders` |
| `ClientTest.test_wait_over_the_cap_fails_at_once` | `TestClientWaitOverTheCapFailsAtOnce` |
| `ClientTest.test_rate_limit_on_the_last_attempt` | `TestClientRateLimitOnTheLastAttempt` |
| `ClientTest.test_wait_budget` | `TestClientWaitBudget` |
| `ClientTest.test_dropped_connection` | `TestClientDroppedConnection` |
| `ClientTest.test_size_caps` | `TestClientSizeCaps` |
| `ClientTest.test_bad_json` | `TestClientBadJSON` |
| `PaginationTest.test_follows_next` | `TestPaginationFollowsNext` |
| `PaginationTest.test_a_next_link_elsewhere_is_refused` | `TestPaginationANextLinkElsewhereIsRefused` |
| `PaginationTest.test_an_empty_next_link_never_truncates` | `TestPaginationAnEmptyNextLinkNeverTruncates` |
| `PaginationTest.test_odd_white_space_in_a_link_never_truncates` | `TestPaginationOddWhiteSpaceInALinkNeverTruncates` |
| `PaginationTest.test_page_cap_and_shape` | `TestPaginationPageCapAndShape` |
| `RedirectTest.test_same_host_keeps_the_token` | `TestRedirectSameHostKeepsTheToken` |
| `RedirectTest.test_refused_targets` | `TestRedirectRefusedTargets` |
| `RedirectTest.test_a_look_alike_host_gets_nothing` | `TestRedirectALookAlikeHostGetsNothing` |
| `RedirectTest.test_a_post_is_never_redirected` | `TestRedirectAPostIsNeverRedirected` |
| `RedirectTest.test_loop_and_missing_location` | `TestRedirectLoopAndMissingLocation` |
| `SecondReviewTest.test_a_cut_error_message_keeps_no_part_of_the_token` | `TestReviewACutErrorMessageKeepsNoPartOfTheToken` |
| `SecondReviewTest.test_a_redirect_with_a_non_ascii_path_is_not_followed` | `TestReviewARedirectWithANonASCIIPathIsNotFollowed` |
| `SecondReviewTest.test_date_forms_of_retry_after` | `TestReviewDateFormsOfRetryAfter` |
| `SecondReviewTest.test_other_forms_of_a_next_link_never_truncate` | `TestReviewOtherFormsOfANextLinkNeverTruncate` |
| `SecondReviewTest.test_a_graphql_error_type_that_is_no_text_is_ignored` | `TestReviewAGraphQLErrorTypeThatIsNoTextIsIgnored` |
| `SecondReviewTest.test_bytes_that_are_not_utf8_in_an_error_message` | `TestReviewBytesThatAreNotUTF8InAnErrorMessage` |
| `SecondReviewTest.test_a_byte_order_mark` | `TestReviewAByteOrderMark` |
| `SecondReviewTest.test_a_short_body_that_is_no_gzip` | `TestReviewAShortBodyThatIsNoGzip` |
| `HostLookAlikeTest.test_a_fork_spelled_with_the_kelvin_sign_is_dropped` | `TestHostAForkSpelledWithTheKelvinSignIsDropped` |
| `GraphQLTest.test_errors` | `TestGraphQLErrors` |
| `GraphQLTest.test_a_query_is_retried` | `TestGraphQLAQueryIsRetried` |
| `DownloadTest.test_tarball_from_codeload_without_the_token` | `TestDownloadTarballFromCodeloadWithoutTheToken` |
| `DownloadTest.test_refused_downloads_leave_no_file` | `TestDownloadRefusedLeavesNoFile` |
| `DownloadTest.test_streamed_download_over_the_cap` | `TestDownloadStreamedOverTheCap` |
| `DownloadTest.test_other_hosts_are_refused` | `TestDownloadOtherHostsAreRefused` |
| `DownloadTest.test_full_sha_only` | `TestDownloadFullSHAOnly` |
| `DownloadTest.test_download_without_gunzip` | `TestDownloadWithoutGunzip` |
| `TrackerTest.test_issue` | `TestTrackerIssue` |
| `TrackerTest.test_edited_issue_and_refusals` | `TestTrackerEditedIssueAndRefusals` |
| `TrackerTest.test_bad_inputs_send_nothing` | `TestTrackerBadInputsSendNothing` |
| `TrackerTest.test_comments_over_two_pages` | `TestTrackerCommentsOverTwoPages` |
| `TrackerTest.test_label_events` | `TestTrackerLabelEvents` |
| `TrackerTest.test_team_membership` | `TestTrackerTeamMembership` |
| `TrackerTest.test_team_that_cannot_be_read` | `TestTrackerTeamThatCannotBeRead` |
| `TrackerTest.test_user_permission` | `TestTrackerUserPermission` |
| `TrackerTest.test_bot_login_is_encoded` | `TestTrackerBotLoginIsEncoded` |
| `TrackerTest.test_labels` | `TestTrackerLabels` |
| `TrackerTest.test_comment_is_posted_once` | `TestTrackerCommentIsPostedOnce` |
| `HostTest.test_branch_head` | `TestHostBranchHead` |
| `HostTest.test_default_branch_head` | `TestHostDefaultBranchHead` |
| `HostTest.test_pulls` | `TestHostPulls` |
| `HostTest.test_pulls_for_head_drops_forks` | `TestHostPullsForHeadDropsForks` |
| `HostTest.test_reviews` | `TestHostReviews` |
| `HostTest.test_create_pull` | `TestHostCreatePull` |
| `HostTest.test_status` | `TestHostStatus` |
| `HostTest.test_pusher_is_open` | `TestHostPusherIsOpen` |
| `YouTrackTest.test_issue` | `TestYouTrackIssue` |
| `YouTrackTest.test_empty_field_and_resolved` | `TestYouTrackEmptyFieldAndResolved` |
| `YouTrackTest.test_issue_refusals` | `TestYouTrackIssueRefusals` |
| `YouTrackTest.test_comments` | `TestYouTrackComments` |
| `YouTrackTest.test_field_history_as_label_events` | `TestYouTrackFieldHistoryAsLabelEvents` |
| `YouTrackTest.test_pages` | `TestYouTrackPages` |
| `YouTrackTest.test_no_teams_and_no_roles` | `TestYouTrackNoTeamsAndNoRoles` |
| `YouTrackTest.test_writes` | `TestYouTrackWrites` |
| `YouTrackTest.test_comment_is_posted_once` | `TestYouTrackCommentIsPostedOnce` |
| `TrackerChoiceTest.test_github` | `TestTrackerChoiceGitHub` |
| `TrackerChoiceTest.test_youtrack` | `TestTrackerChoiceYouTrack` |
| `TrackerChoiceTest.test_refusals` | `TestTrackerChoiceRefusals` |

### `test_guard.py`

Go: `guard_test.go`.

| Python | Go |
|---|---|
| `GuardTest.test_gate1_starts_an_intent_run` | `TestGuardGate1StartsAnIntentRun` |
| `GuardTest.test_the_run_value_output_names_the_attempt` | `TestGuardTheRunValueOutputNamesTheAttempt` |
| `GuardTest.test_git_gets_the_token_as_a_header_only` | `TestGuardGitGetsTheTokenAsAHeaderOnly` |
| `GuardTest.test_gate2_exports_the_approved_commit` | `TestGuardGate2ExportsTheApprovedCommit` |
| `GuardTest.test_a_download_that_is_no_tar_file_fails` | `TestGuardADownloadThatIsNoTarFileFails` |
| `GuardTest.test_moved_branch_stops_the_ticket` | `TestGuardMovedBranchStopsTheTicket` |
| `GuardTest.test_actor_not_allowed_stops_the_ticket` | `TestGuardActorNotAllowedStopsTheTicket` |
| `GuardTest.test_a_deleted_stop_comment_does_not_restart` | `TestGuardADeletedStopCommentDoesNotRestart` |
| `GuardTest.test_an_emptied_stop_comment_does_not_restart` | `TestGuardAnEmptiedStopCommentDoesNotRestart` |
| `GuardTest.test_closed_ticket_is_ignored` | `TestGuardClosedTicketIsIgnored` |
| `GuardTest.test_other_ref_is_refused` | `TestGuardOtherRefIsRefused` |
| `GuardTest.test_bad_key_is_refused_before_any_call` | `TestGuardBadKeyIsRefusedBeforeAnyCall` |
| `GuardTest.test_secret_of_another_job_aborts` | `TestGuardSecretOfAnotherJobAborts` |
| `GuardTest.test_tokens_are_required` | `TestGuardTokensAreRequired` |
| `GuardTest.test_tracker_error_is_a_transport_error` | `TestGuardTrackerErrorIsATransportError` |
| `GuardTest.test_groups_and_codeowners_resolve_to_account_ids` | `TestGuardGroupsAndCodeownersResolveToAccountIDs` |
| `GuardTest.test_odd_environments_fail_closed` | `TestGuardOddEnvironmentsFailClosed` |
| `GuardTest.test_a_failed_start_post_still_gives_the_run_key` | `TestGuardAFailedStartPostStillGivesTheRunKey` |
| `GuardTest.test_init_gate` | `TestGuardInitGate` |

### `test_fetch.py`

Go: `fetch_test.go`.

| Python | Go |
|---|---|
| `FetchTest.test_writes_ticket_and_comments` | `TestFetchWritesTicketAndComments` |
| `FetchTest.test_job_secret_of_another_job_aborts` | `TestFetchJobSecretOfAnotherJobAborts` |
| `FetchTest.test_no_token` | `TestFetchNoToken` |
| `FetchTest.test_init_gate_and_config` | `TestFetchInitGateAndConfig` |
| `FetchTest.test_broken_guard_file` | `TestFetchBrokenGuardFile` |
| `FetchTest.test_missing_approval_fails_the_check` | `TestFetchMissingApprovalFailsTheCheck` |
| `FetchTest.test_changed_ticket_fails_the_check` | `TestFetchChangedTicketFailsTheCheck` |
| `FetchTest.test_tracker_error_is_a_transport_error` | `TestFetchTrackerErrorIsATransportError` |
| `FetchTest.test_redirect_is_not_followed` | `TestFetchRedirectIsNotFollowed` |
| `FetchTest.test_unexpected_secret_aborts_before_any_call` | `TestFetchUnexpectedSecretAbortsBeforeAnyCall` |

### `test_agent.py`

Go: `agent_test.go`.

| Python | Go |
|---|---|
| `AgentTest.test_spec_run_writes_patch_result_and_record` | `TestAgentSpecRunWritesPatchResultAndRecord` |
| `AgentTest.test_the_harness_gets_a_clean_environment_and_a_fixed_command` | `TestAgentTheHarnessGetsACleanEnvironmentAndAFixedCommand` |
| `AgentTest.test_ticket_text_cannot_close_its_block` | `TestAgentTicketTextCannotCloseItsBlock` |
| `AgentTest.test_plan_gets_no_ticket_text` | `TestAgentPlanGetsNoTicketText` |
| `AgentTest.test_a_flag_the_project_forbids_stops_the_run` | `TestAgentAFlagTheProjectForbidsStopsTheRun` |
| `AgentTest.test_harness_failures` | `TestAgentHarnessFailures` |
| `AgentTest.test_intent_ready_and_not_ready` | `TestAgentIntentReadyAndNotReady` |
| `AgentTest.test_the_images_a_copied_section_may_hold` | `TestAgentTheImagesACopiedSectionMayHold` |
| `AgentTest.test_intent_section_rules_need_no_model` | `TestAgentIntentSectionRulesNeedNoModel` |
| `AgentTest.test_a_child_that_holds_the_output_is_waited_for` | `TestAgentAChildThatHoldsTheOutputIsWaitedFor` |
| `AgentTest.test_a_killed_harness_records_the_signal` | `TestAgentAKilledHarnessRecordsTheSignal` |
| `AgentTest.test_a_link_loop_inside_the_export_is_taken` | `TestAgentALinkLoopInsideTheExportIsTaken` |
| `AgentTest.test_environment_and_input_refusals` | `TestAgentEnvironmentAndInputRefusals` |
| `AgentTest.test_a_git_folder_the_harness_makes_means_no_patch` | `TestAgentAGitFolderTheHarnessMakesMeansNoPatch` |
| `AgentTest.test_a_replaced_or_unreadable_export_means_no_patch` | `TestAgentAReplacedOrUnreadableExportMeansNoPatch` |
| `AgentTest.test_the_other_git_files_are_allowed` | `TestAgentTheOtherGitFilesAreAllowed` |
| `AgentTest.test_bad_archives_reach_no_model` | `TestAgentBadArchivesReachNoModel` |

### `test_proxy.py`

Go: `proxy_test.go`.

| Python | Go |
|---|---|
| `ProxyTest.test_forwards_the_checked_body_with_the_real_key` | `TestProxyForwardsTheCheckedBodyWithTheRealKey` |
| `ProxyTest.test_reserializes_and_defaults` | `TestProxyReserializesAndDefaults` |
| `ProxyTest.test_leading_slashes_collapse_as_in_http_server` | `TestProxyLeadingSlashesCollapseAsInHTTPServer` |
| `ProxyTest.test_options_for_the_whole_server_is_refused` | `TestProxyOptionsForTheWholeServerIsRefused` |
| `ProxyTest.test_passes_an_upstream_error_on` | `TestProxyPassesAnUpstreamErrorOn` |
| `ProxyTest.test_unreachable_upstream` | `TestProxyUnreachableUpstream` |
| `ProxyTest.test_only_inline_sources` | `TestProxyOnlyInlineSources` |
| `ProxyTest.test_refusals` | `TestProxyRefusals` |
| `ProxyTest.test_needs_the_real_token_and_a_listen_address` | `TestProxyNeedsTheRealTokenAndAListenAddress` |

### `test_check.py`

Go: `check_test.go`.

| Python | Go |
|---|---|
| `CheckTest.test_every_case_gives_the_expected_verdict` | `TestCheckEveryCaseGivesTheExpectedVerdict` |
| `CheckTest.test_the_basics_fail_and_pass_as_they_should` | `TestCheckTheBasicsFailAndPassAsTheyShould` |
| `CheckTest.test_messages_go_to_the_log` | `TestCheckMessagesGoToTheLog` |
| `CheckTest.test_rows_are_escaped_in_the_log` | `TestCheckRowsAreEscapedInTheLog` |
| `CheckTest.test_a_link_name_that_is_not_utf8` | `TestCheckALinkNameThatIsNotUTF8` |
| `CheckTest.test_link_rows_keep_the_order_of_python_names` | `TestCheckLinkRowsKeepTheOrderOfPythonNames` |
| `CheckTest.test_missing_patch` | `TestCheckMissingPatch` |
| `CheckTest.test_secret_in_env_refused` | `TestCheckSecretInEnvRefused` |
| `CheckTest.test_broken_inputs` | `TestCheckBrokenInputs` |
| `CheckTest.test_broken_export` | `TestCheckBrokenExport` |
| `CheckTest.test_init_gate_and_config` | `TestCheckInitGateAndConfig` |

### `test_checks.py`

Go: `check_test.go`, `runtests_test.go`.

| Python | Go |
|---|---|
| `CheckTest.test_missing_patch_fails_the_check` | `TestCheckMissingPatch` |
| `RunTestsTest.test_passing_tests_see_the_patch` | `TestRunTestsPassingTestsSeeThePatch` |
| `RunTestsTest.test_failing_twice` | `TestRunTestsFailingTwice` |

### `test_run_tests.py`

Go: `runtests_test.go`.

| Python | Go |
|---|---|
| `RunTestsTest.test_the_patch_makes_the_tests_pass` | `TestRunTestsThePatchMakesTheTestsPass` |
| `RunTestsTest.test_the_child_gets_no_runner_variables` | `TestRunTestsTheChildGetsNoRunnerVariables` |
| `RunTestsTest.test_failing_twice_is_exit_6` | `TestRunTestsFailingTwiceIsExit6` |
| `RunTestsTest.test_a_flaky_test_passes_on_retry` | `TestRunTestsAFlakyTestPassesOnRetry` |
| `RunTestsTest.test_an_old_log_is_replaced` | `TestRunTestsAnOldLogIsReplaced` |
| `RunTestsTest.test_the_log_is_cut` | `TestRunTestsTheLogIsCut` |
| `RunTestsTest.test_an_empty_patch_has_nothing_to_test` | `TestRunTestsAnEmptyPatchHasNothingToTest` |
| `RunTestsTest.test_a_missing_or_broken_patch_fails_the_check` | `TestRunTestsAMissingOrBrokenPatchFailsTheCheck` |
| `RunTestsTest.test_a_missing_program_is_127` | `TestRunTestsAMissingProgramIs127` |
| `RunTestsTest.test_trial_runs_the_repo_without_a_patch` | `TestRunTestsTrialRunsTheRepoWithoutAPatch` |
| `RunTestsTest.test_gates_of_the_command` | `TestRunTestsGatesOfTheCommand` |

### `test_publish.py`

Go: `publish_test.go`.

| Python | Go |
|---|---|
| `PublishTest.test_a_ticket_goes_from_intent_to_pull_request` | `TestPublishATicketGoesFromIntentToPullRequest` |
| `PublishTest.test_questions_wait_and_push_nothing` | `TestPublishQuestionsWaitAndPushNothing` |
| `PublishTest.test_not_ready_waits` | `TestPublishNotReadyWaits` |
| `PublishTest.test_ready_with_a_bad_section_is_refused` | `TestPublishReadyWithABadSectionIsRefused` |
| `PublishTest.test_ticket_edited_during_the_run_stops` | `TestPublishTicketEditedDuringTheRunStops` |
| `PublishTest.test_a_stop_in_the_label_history_stops` | `TestPublishAStopInTheLabelHistoryStops` |
| `PublishTest.test_a_disabled_factory_writes_nothing` | `TestPublishADisabledFactoryWritesNothing` |
| `PublishTest.test_the_checks_run_again_with_the_own_secrets` | `TestPublishTheChecksRunAgainWithTheOwnSecrets` |
| `PublishTest.test_a_checked_off_task_is_published` | `TestPublishACheckedOffTaskIsPublished` |
| `PublishTest.test_the_rules_judge_the_commit_not_a_converted_copy` | `TestPublishTheRulesJudgeTheCommitNotAConvertedCopy` |
| `PublishTest.test_a_folder_and_a_file_may_swap` | `TestPublishAFolderAndAFileMaySwap` |
| `PublishTest.test_a_claimed_executable_mode_is_refused` | `TestPublishAClaimedExecutableModeIsRefused` |
| `PublishTest.test_a_patch_that_changes_nothing_is_refused` | `TestPublishAPatchThatChangesNothingIsRefused` |
| `PublishTest.test_a_quote_in_a_header_path_is_not_pushed` | `TestPublishAQuoteInAHeaderPathIsNotPushed` |
| `PublishTest.test_an_empty_build_is_refused` | `TestPublishAnEmptyBuildIsRefused` |
| `PublishTest.test_a_build_that_edits_and_deletes_is_published` | `TestPublishABuildThatEditsAndDeletesIsPublished` |
| `PublishTest.test_missing_outputs` | `TestPublishMissingOutputs` |
| `PublishTest.test_gates_of_the_command` | `TestPublishGatesOfTheCommand` |

### `test_failure.py`

Go: `failure_test.go`.

| Python | Go |
|---|---|
| `FailureTest.test_exit_table` | `TestFailureExitTable` |
| `FailureTest.test_a_terminal_stop_adds_the_label_first` | `TestFailureATerminalStopAddsTheLabelFirst` |
| `FailureTest.test_it_moves_from_any_state` | `TestFailureItMovesFromAnyState` |
| `FailureTest.test_tests_failed_go_to_build_failed` | `TestFailureTestsFailedGoToBuildFailed` |
| `FailureTest.test_build_failed_leaves_a_stopped_ticket_alone` | `TestFailureBuildFailedLeavesAStoppedTicketAlone` |
| `FailureTest.test_an_unfinished_job_is_a_crash` | `TestFailureAnUnfinishedJobIsACrash` |
| `FailureTest.test_no_failed_code_with_a_run_key_is_a_crash` | `TestFailureNoFailedCodeWithARunKeyIsACrash` |
| `FailureTest.test_silent_cases` | `TestFailureSilentCases` |
| `FailureTest.test_kill_switch` | `TestFailureKillSwitch` |
| `FailureTest.test_a_result_of_this_run_is_enough` | `TestFailureAResultOfThisRunIsEnough` |
| `FailureTest.test_other_markers_do_not_hide_a_crash` | `TestFailureOtherMarkersDoNotHideACrash` |
| `FailureTest.test_a_bad_run_value_counts_no_result` | `TestFailureABadRunValueCountsNoResult` |
| `FailureTest.test_a_failed_label_add_still_posts_the_stop` | `TestFailureAFailedLabelAddStillPostsTheStop` |
| `FailureTest.test_bad_inputs` | `TestFailureBadInputs` |

### `test_init.py`

Go: `init_test.go`.

| Python | Go |
|---|---|
| `InitGateTest.test_cloud_command_before_init` | `TestInitGateCloudCommandBeforeInit` |
| `InitGateTest.test_apply_with_a_bad_hash_is_refused` | `TestInitGateApplyWithABadHashIsRefused` |
| `ListingLimitsTest.test_too_many_files` | `TestInitLimitsTooManyFiles` |
| `ListingLimitsTest.test_too_many_empty_folders` | `TestInitLimitsTooManyEmptyFolders` |
| `ListingLimitsTest.test_too_many_bytes` | `TestInitLimitsTooManyBytes` |
| `ListingLimitsTest.test_a_path_listed_twice` | `TestInitLimitsAPathListedTwice` |
| `ScanTest.test_healthy_repo` | `TestInitScanHealthyRepo` |
| `ScanTest.test_rules` | `TestInitScanRules` |
| `ScanTest.test_symlinks_and_submodules_in_build_paths` | `TestInitScanSymlinksAndSubmodulesInBuildPaths` |
| `ScanTest.test_harness_settings_that_are_a_link_or_too_large` | `TestInitScanHarnessSettingsThatAreALinkOrTooLarge` |
| `ScanTest.test_a_linked_claude_folder_blocks` | `TestInitScanALinkedClaudeFolderBlocks` |
| `ScanTest.test_hostile_paths_are_escaped` | `TestInitScanHostilePathsAreEscaped` |
| `ScanTest.test_an_extension_that_is_not_utf8` | `TestInitScanAnExtensionThatIsNotUTF8` |
| `ScanTest.test_an_extension_cannot_close_the_fence` | `TestInitScanAnExtensionCannotCloseTheFence` |
| `ScanTest.test_greek_final_sigma` | `TestInitScanGreekFinalSigma` |
| `ScanTest.test_git_reads_nothing_hostile` | `TestInitScanGitReadsNothingHostile` |
| `AskTest.test_ask_writes_only_the_draft` | `TestInitAskWritesOnlyTheDraft` |
| `AskTest.test_the_diff_escapes_the_old_file` | `TestInitAskTheDiffEscapesTheOldFile` |
| `AskTest.test_apply_writes_the_files` | `TestInitAskApplyWritesTheFiles` |
| `AskTest.test_modes_under_another_umask` | `TestInitAskModesUnderAnotherUmask` |
| `AskTest.test_unknown_answers_leave_nulls_and_no_init_block` | `TestInitAskUnknownAnswersLeaveNullsAndNoInitBlock` |
| `AskTest.test_bad_answers_are_asked_again` | `TestInitAskBadAnswersAreAskedAgain` |
| `AskTest.test_five_bad_answers` | `TestInitAskFiveBadAnswers` |
| `AskTest.test_bad_list_and_key_pattern` | `TestInitAskBadListAndKeyPattern` |
| `AskTest.test_end_of_input_takes_the_default` | `TestInitAskEndOfInputTakesTheDefault` |
| `AskTest.test_no_terminal` | `TestInitAskNoTerminal` |
| `AskTest.test_existing_config_asks_only_nulls` | `TestInitAskExistingConfigAsksOnlyNulls` |
| `AskTest.test_a_blocker_turns_the_factory_off` | `TestInitAskABlockerTurnsTheFactoryOff` |
| `AskTest.test_crlf_config_is_rewritten` | `TestInitAskCRLFConfigIsRewritten` |
| `AskTest.test_a_symlinked_committed_config_is_refused` | `TestInitAskASymlinkedCommittedConfigIsRefused` |
| `AskTest.test_a_committed_config_that_is_too_large` | `TestInitAskRefusedCommittedConfigs` |
| `AskTest.test_a_committed_config_that_is_not_utf8` | `TestInitAskRefusedCommittedConfigs` |
| `AskTest.test_a_factory_folder_that_is_a_file` | `TestInitAskRefusedCommittedConfigs` |
| `AskTest.test_a_config_that_is_a_folder` | `TestInitAskRefusedCommittedConfigs` |
| `AskTest.test_a_config_name_that_macos_reads_as_the_config` | `TestInitAskAConfigNameThatMacOSReadsAsTheConfig` |
| `AskTest.test_a_null_config_fails_the_schema` | `TestInitAskANullConfigFailsTheSchema` |
| `AskTest.test_a_config_that_the_strict_reader_refuses` | `TestInitAskAConfigThatTheStrictReaderRefuses` |
| `AskTest.test_an_answer_that_is_not_utf8_crashes` | `TestInitAskAnAnswerThatIsNotUTF8Crashes` |
| `AskTest.test_the_draft_name_follows_links` | `TestInitAskTheDraftNameFollowsLinks` |
| `ErrorOrderTest.test_arguments_before_the_repo` | `TestInitErrorsArgumentsBeforeTheRepo` |
| `ErrorOrderTest.test_the_repo_before_the_terminal` | `TestInitErrorsTheRepoBeforeTheTerminal` |
| `ErrorOrderTest.test_the_committed_config_before_the_terminal` | `TestInitErrorsTheCommittedConfigBeforeTheTerminal` |
| `ErrorOrderTest.test_packed_refs_and_a_detached_head` | `TestInitErrorsPackedRefsAndADetachedHead` |
| `ApplyRefusalTest.test_no_draft` | `TestInitApplyNoDraft` |
| `ApplyRefusalTest.test_another_hash_or_head` | `TestInitApplyAnotherHashOrHead` |
| `ApplyRefusalTest.test_an_edited_target` | `TestInitApplyAnEditedTarget` |
| `ApplyRefusalTest.test_an_edited_draft` | `TestInitApplyAnEditedDraft` |
| `ApplyRefusalTest.test_a_linked_folder` | `TestInitApplyALinkedFolder` |
| `ApplyRefusalTest.test_a_target_that_is_a_link_or_a_folder` | `TestInitApplyATargetThatIsALinkOrAFolder` |
| `ApplyRefusalTest.test_a_dangling_link_in_the_definition_of_done` | `TestInitApplyADanglingLinkInTheDefinitionOfDone` |
| `ApplyRefusalTest.test_no_planted_temp_link_is_followed` | `TestInitApplyNoPlantedTempLinkIsFollowed` |

### `test_doctor.py`

Go: `doctor_test.go`.

| Python | Go |
|---|---|
| `DoctorTest.test_a_ready_project` | `TestDoctorAReadyProject` |
| `DoctorTest.test_finds_problems` | `TestDoctorFindsProblems` |
| `DoctorTest.test_config_rows` | `TestDoctorConfigRows` |
| `DoctorTest.test_a_schema_problem` | `TestDoctorASchemaProblem` |
| `DoctorTest.test_no_config_or_no_json` | `TestDoctorNoConfigOrNoJSON` |
| `DoctorTest.test_a_build_path_outside_the_shared_subset_is_reported` | `TestDoctorABuildPathOutsideTheSharedSubsetIsReported` |
| `DoctorTest.test_a_build_path_nobody_can_read_crashes` | `TestDoctorABuildPathNobodyCanReadCrashes` |
| `DoctorTest.test_a_lone_surrogate_in_a_key_is_not_json` | `TestDoctorALoneSurrogateInAKeyIsNotJSON` |
| `DoctorTest.test_repo_text_makes_no_new_line` | `TestDoctorRepoTextMakesNoNewLine` |
| `DoctorTest.test_a_committed_config_that_cannot_be_read` | `TestDoctorACommittedConfigThatCannotBeRead` |
| `DoctorTest.test_a_closed_pipe_is_an_exit_code_not_a_signal` | `TestDoctorAClosedPipeIsAnExitCodeNotASignal` |
| `DoctorTest.test_shapes_that_crash` | `TestDoctorShapesThatCrash` |
| `DoctorTest.test_a_folder_that_is_no_repo` | `TestDoctorAFolderThatIsNoRepo` |
| `DoctorTest.test_reads_the_commit_not_the_work_tree` | `TestDoctorReadsTheCommitNotTheWorkTree` |
| `DoctorTest.test_youtrack_needs_no_events_workflow` | `TestDoctorYouTrackNeedsNoEventsWorkflow` |
| `DoctorTest.test_youtrack_checks_an_events_workflow_that_is_there` | `TestDoctorYouTrackChecksAnEventsWorkflowThatIsThere` |
| `DoctorTest.test_every_edit_of_a_factory_workflow_fails` | `TestDoctorEveryEditOfAFactoryWorkflowFails` |
| `DoctorTest.test_a_secret_in_the_events_workflow_fails` | `TestDoctorASecretInTheEventsWorkflowFails` |
| `DoctorTest.test_the_job_limit_follows_the_config` | `TestDoctorTheJobLimitFollowsTheConfig` |
| `DoctorTest.test_the_factory_workflow_needs_a_config` | `TestDoctorTheFactoryWorkflowNeedsAConfig` |
| `DoctorTest.test_codeowners` | `TestDoctorCodeowners` |
| `DoctorTest.test_an_unreadable_codeowners_does_not_fall_through` | `TestDoctorAnUnreadableCodeownersDoesNotFallThrough` |
| `DoctorTest.test_a_linked_codeowners_does_not_fall_through` | `TestDoctorALinkedCodeownersDoesNotFallThrough` |
| `DoctorTest.test_an_unsupported_codeowners_line` | `TestDoctorAnUnsupportedCodeownersLine` |
| `DoctorTest.test_codeowners_needs_committed_files` | `TestDoctorCodeownersNeedsCommittedFiles` |
| `DoctorTest.test_codeowners_and_invalid_build_paths` | `TestDoctorCodeownersAndInvalidBuildPaths` |
| `DoctorTest.test_a_build_path_is_matched_in_its_normalized_form` | `TestDoctorABuildPathIsMatchedInItsNormalizedForm` |
| `DoctorTest.test_a_youtrack_comment_authors_of_the_wrong_type` | `TestDoctorAYouTrackCommentAuthorsOfTheWrongType` |
| `DoctorTest.test_codeowners_work_limit` | `TestDoctorCodeownersWorkLimit` |
| `DoctorTest.test_a_config_that_is_no_object` | `TestDoctorAConfigThatIsNoObject` |
| `DoctorTest.test_a_config_section_of_the_wrong_type` | `TestDoctorAConfigSectionOfTheWrongType` |
| `DoctorTest.test_blank_lines_do_not_slow_the_lint` | `TestDoctorBlankLinesDoNotSlowTheLint` |
| `DoctorTest.test_an_empty_definition_of_done` | `TestDoctorAnEmptyDefinitionOfDone` |
| `CodeownersTest.test_matching` | `TestDoctorCodeownersMatching` |
| `CodeownersTest.test_unsupported` | `TestDoctorCodeownersUnsupported` |

### `test_workflow.py`

Go: `workflow_test.go`.

| Python | Go |
|---|---|
| `RenderTest.test_templates_render_and_pass_the_lint` | `TestWorkflowTemplatesRenderAndPassTheLint` |
| `RenderTest.test_bad_values_are_refused` | `TestWorkflowBadValuesAreRefused` |
| `RenderTest.test_a_missing_value_is_refused` | `TestWorkflowAMissingValueIsRefused` |
| `LintTest.test_an_unpinned_action` | `TestWorkflowLintAnUnpinnedAction` |
| `LintTest.test_an_expression_in_run` | `TestWorkflowLintAnExpressionInRun` |
| `LintTest.test_a_secret_the_job_may_not_hold` | `TestWorkflowLintASecretTheJobMayNotHold` |
| `LintTest.test_a_wrong_environment` | `TestWorkflowLintAWrongEnvironment` |
| `LintTest.test_an_artifact_pattern` | `TestWorkflowLintAnArtifactPattern` |
| `LintTest.test_leftover_placeholders` | `TestWorkflowLintLeftoverPlaceholders` |
| `LintTest.test_warnings` | `TestWorkflowLintWarnings` |
| `LintTest.test_unicode_spaces_and_words` | `TestWorkflowLintUnicodeSpacesAndWords` |
| `LintTest.test_forms_the_lint_does_not_see` | `TestWorkflowLintFormsItDoesNotSee` |
| `LintTest.test_a_job_named_twice_keeps_the_last` | `TestWorkflowLintAJobNamedTwiceKeepsTheLast` |

### `test_fake_github.py`

Go: `fakes_test.go`.

| Python | Go |
|---|---|
| `FakeGitHubTest.test_serves_a_code_host_route_and_logs_it` | `TestFakeGitHubServesACodeHostRouteAndLogsIt` |

### `test_guard_parity.py`

Compares Python and Go. Both answers were frozen on Python 3.13 (`freeze_golden.py`); `golden_test.go` replays them.

| Python | Go |
|---|---|
| `GuardParityTest.test_recorded_unit_test_cases` | `TestGoldenGuardCases`, `TestGoldenFetchCases` |
| `GuardParityTest.test_random_histories` | `TestGoldenGuardHistories` |
| `GuardParityTest.test_small_functions` | `TestGoldenSmallCases` |

### `test_parity.py`

Compares Python and Go. Both answers were frozen on Python 3.13 (`freeze_golden.py`); `golden_test.go` replays them.

| Python | Go |
|---|---|
| `ParityTest.test_python_and_go_answer_alike` | `TestGoldenParity` |

### `test_setup_parity.py`

Compares Python and Go. Both answers were frozen on Python 3.13 (`freeze_golden.py`); `golden_test.go` replays them. The render and mismatch cases depend on the workflow templates, which change later, so they are plain Go cases.

| Python | Go |
|---|---|
| `ProbeParityTest.test_unified_diff` | `TestGoldenSetupProbe` |
| `ProbeParityTest.test_codeowners` | `TestGoldenSetupProbe` |
| `ProbeParityTest.test_first_mismatch` | `TestFirstMismatch`, `TestFirstMismatchHoldsValuesEqual` (`internal/workflow`) |
| `ProbeParityTest.test_lint` | `TestGoldenSetupProbe` |
| `ProbeParityTest.test_render` | `TestBadAndMissingValuesAreRefused` (`internal/workflow`), `TestWorkflow*` |
| `ProbeParityTest.test_escape` | `TestGoldenSetupProbe` |
| `ProgramParityTest.test_scan_and_doctor` | `TestGoldenScanAndDoctor` |
| `ProgramParityTest.test_ask_and_apply` | `TestGoldenAskAndApply` |
| `ProgramParityTest.test_go_refuses_what_it_cannot_do_safely` | `TestInitAskHomeMustBeAbsolute`, `TestInitAskARegexOutsideTheSubsetIsAskedAgain`, `TestInitAskWritesThroughNoLinkPlantedByTheDraft` |

## In-Process Tests

The Python tests that call functions of `factory/`. Their twins are Go unit tests next to the code, outside-in
tests, or golden replay (`golden_test.go`).

### `test_agent.py`

| Python | Go |
|---|---|
| `PromptTest.test_block_escapes_closing_marker` | `TestTicketBlock` `TestRender` `TestShippedPromptsRender` |
| `PromptTest.test_plan_and_build_get_no_ticket_text` | `TestTicketBlock` `TestRender` `TestShippedPromptsRender` |
| `PromptTest.test_caps` | `TestTicketBlock` `TestRender` `TestShippedPromptsRender` |
| `PromptTest.test_render_replaces_only_two_placeholders` | `TestTicketBlock` `TestRender` `TestShippedPromptsRender` |
| `PromptTest.test_shipped_prompts_render` | `TestTicketBlock` `TestRender` `TestShippedPromptsRender` |
| `PromptTest.test_result_doc` | `TestResultDoc` |
| `ToolMapTest.test_plan_tools_from_shipped_block` | `TestMapTools` |
| `ToolMapTest.test_build_gets_no_shell_while_egress_open` | `TestMapTools` |
| `ToolMapTest.test_prefix_needs_closed_egress` | `TestMapTools` |
| `ToolMapTest.test_read_only_has_no_tools` | `TestMapTools` |
| `ToolMapTest.test_refused_entries` | `TestMapTools` |
| `ToolMapTest.test_command_shape` | `TestBuildCommandShape` |
| `ToolMapTest.test_forbidden_flag_guard` | `TestForbiddenFlagGuard` `TestAgentAFlagTheProjectForbidsStopsTheRun` |
| `ToolMapTest.test_env` | `TestBuildEnv` `TestAgentTheHarnessGetsACleanEnvironmentAndAFixedCommand` |
| `ToolMapTest.test_forbidden_env_cannot_steer_harness` | `TestBuildEnv` `TestTheHarnessGetsNoWebToolsAndSendsNoTelemetry` |
| `ToolMapTest.test_framework_env_cannot_steer_harness` | `TestBuildEnv` |
| `ToolMapTest.test_config_refuses_reserved_framework_env` | `TestProblems` `TestConfigRuleCases` |
| `ToolMapTest.test_parse_output` | `TestParseOutput` |
| `UnpackTest.test_strips_top_folder` | `TestUnpack` |
| `UnpackTest.test_refuses_bad_entries` | `TestUnpackRefuses` `TestAgentBadArchivesReachNoModel` |
| `UnpackTest.test_symlink_chains` | `TestUnpackRefuses` `TestUnpackLinkChainStaysInside` |
| `UnpackTest.test_post_check_catches_a_link_an_old_filter_let_through` | Python only: it mocks the `tarfile` filter. Go writes each entry itself and checks every link after it (`TestUnpackLinkChainStaysInside`). |
| `UnpackTest.test_inside_links_are_fine` | `TestUnpack` |
| `UnpackTest.test_two_top_folders` | `TestUnpack` |
| `AgentStepTest.test_all_harness_calls_share_one_time_budget` | `TestHarnessCallsShareOneTimeBudget` |
| `AgentStepTest.test_spec_run_writes_patch_and_result` | `TestAgentSpecRunWritesPatchResultAndRecord` |
| `AgentStepTest.test_build_prompt_has_no_ticket_text_and_no_shell` | `TestAgentPlanGetsNoTicketText` `TestMapTools` |
| `AgentStepTest.test_questions_result` | `TestResultDoc` |
| `AgentStepTest.test_harness_error_is_check_failed` | `TestAgentHarnessFailures` |
| `AgentStepTest.test_env_refusals` | `TestAgentEnvironmentAndInputRefusals` |
| `AgentStepTest.test_ticket_hash_mismatch` | `TestAgentEnvironmentAndInputRefusals` |
| `AgentStepTest.test_unbuilt_phase` | `TestAgentEnvironmentAndInputRefusals` |
| `IntentStepTest.test_ready` | `TestAgentIntentReadyAndNotReady` |
| `IntentStepTest.test_ticket_text_cannot_close_its_block` | `TestAgentTicketTextCannotCloseItsBlock` |
| `IntentStepTest.test_fixed_checks_fail_before_the_model` | `TestAgentIntentSectionRulesNeedNoModel` |
| `IntentStepTest.test_unclear_answers_are_not_ready` | `TestAgentIntentReadyAndNotReady` |
| `IntentStepTest.test_not_ready_keeps_capped_questions` | `TestAssessDocKeepsOnlyWhatTheVerdictAllows` `TestAgentIntentReadyAndNotReady` |
| `SkippedNamesTest.test_links_and_oversized_files_are_named` | `TestReadFilesNamesLinksAndOversizedFiles` |

### `test_check.py`

| Python | Go |
|---|---|
| `PatchParserTest.test_kinds` | `TestParseGit*` |
| `PatchParserTest.test_binary_and_symlink` | `TestParseGit*` |
| `PatchParserTest.test_odd_names_and_empty_file` | `TestParseGit*` |
| `PatchParserTest.test_quoted_path_refused` | `TestParseGit*` |
| `PatchParserTest.test_garbage` | `TestParseGit*` |
| `PatchParserTest.test_lying_hunk_counts` | `TestParseGit*` |
| `RowsTest.test_clean_spec_run_passes` | `TestRows*` |
| `RowsTest.test_spec_run_writing_plan_file` | `TestRows*` |
| `RowsTest.test_spec_run_touching_code` | `TestRows*` |
| `RowsTest.test_spec_missing_required_file` | `TestRows*` |
| `RowsTest.test_other_change_folder` | `TestRows*` |
| `RowsTest.test_harness_config_rule_parses_json` | `TestRows*` |
| `RowsTest.test_harness_config_always_fails` | `TestRows*` |
| `RowsTest.test_rendered_content` | `TestRows*` |
| `RowsTest.test_build_scope_and_checkoffs` | `TestRows*` |
| `RowsTest.test_build_cannot_touch_approved_docs` | `TestRows*` |
| `RowsTest.test_unicode_paths` | `TestRows*` |
| `RowsTest.test_patch_shape` | `TestRows*` |
| `RowsTest.test_secrets_invisible_and_forgery` | `TestRows*` |
| `RowsTest.test_own_secret_value` | `TestRows*` |
| `RowsTest.test_posted_text_rules` | `TestRows*` |
| `RowsTest.test_copy_detector` | `TestRows*` |
| `RowsTest.test_questions_rules` | `TestRows*` |
| `RowsTest.test_result_missing_or_wrong_kind` | `TestRows*` |
| `RowsTest.test_harness_record` | `TestRows*` |
| `RowsTest.test_size_cap` | `TestRows*` |
| `RowsTest.test_ref_key_kill_switch_ticket` | `TestRows*` |
| `RowsTest.test_test_command` | `TestRows*` |
| `RowsTest.test_config_scan` | `TestRows*` |
| `RowsTest.test_unreadable_patch` | `TestRows*` |
| `CommandTest.test_pass` | `TestCheckEveryCaseGivesTheExpectedVerdict` |
| `CommandTest.test_patch_that_does_not_apply` | `TestCheckEveryCaseGivesTheExpectedVerdict` |
| `CommandTest.test_missing_patch` | `TestCheckMissingPatch` `TestCheckAMissingPatchFailsAnIntentRun` |
| `CommandTest.test_secret_in_env_refused` | `TestCheckSecretInEnvRefused` |

### `test_check_script.py`

| Python | Go |
|---|---|
| `CheckScript.test_all_runs_every_step` | Ported in plan group 4, with the new `scripts/check.sh`. |
| `CheckScript.test_every_listed_module_runs` | Ported in plan group 4, with the new `scripts/check.sh`. |
| `CheckScript.test_modes_run_only_their_steps` | Ported in plan group 4, with the new `scripts/check.sh`. |
| `CheckScript.test_each_failing_step_fails_the_script` | Ported in plan group 4, with the new `scripts/check.sh`. |
| `CheckScript.test_unformatted_go_file_fails` | Ported in plan group 4, with the new `scripts/check.sh`. |
| `CheckScript.test_unknown_argument_runs_nothing` | Ported in plan group 4, with the new `scripts/check.sh`. |
| `CheckScript.test_ci_uses_the_script_and_holds_no_module_list` | Ported in plan group 4, with the new `scripts/check.sh`. |

### `test_ci_pins.py`

| Python | Go |
|---|---|
| `CiPinTest.test_every_action_is_pinned` | Ported in plan group 4. |
| `CiPinTest.test_checkout_is_the_shipped_one` | Ported in plan group 4. |
| `CiPinTest.test_the_rule_rejects` | Ported in plan group 4. |

### `test_cli.py`

| Python | Go |
|---|---|
| `ConfigCommandTest.test_validate_ok` | `TestConfigValidateOK` |
| `ConfigCommandTest.test_validate_problem_names_key_path` | `TestConfigValidateNamesTheKeyPath` |
| `ConfigCommandTest.test_validate_json` | `TestConfigValidateJSON` |
| `ConfigCommandTest.test_validate_missing_or_broken_file` | `TestConfigMissing` `TestConfigDuplicateKey` |
| `ConfigCommandTest.test_show_plain_and_json` | `TestConfigShowJSON` |
| `ConfigCommandTest.test_show_effective_names_sources` | `TestConfigShowOutput` |
| `ConfigCommandTest.test_crash_inputs_exit_4_or_7` | `TestConfigCrashInputs` |
| `ConfigCommandTest.test_show_effective_on_non_object` | `TestConfigShowEffectiveNeedsAnObject` |
| `InitGateTest.test_cloud_command_needs_init` | `TestInitGateCloudCommandBeforeInit` |
| `InitGateTest.test_init_doctor_config_skip_the_check` | `TestInitDoctorAndConfigSkipTheInitCheck` |
| `InitGateTest.test_not_built_after_init` | `TestNotBuiltCommandExits1` |
| `InitGateTest.test_every_command_has_an_entry` | `TestNotBuilt` |
| `UsageTest.test_usage_error_exits_1_not_2` | `TestUsageErrorsExit1Not2` |
| `PyzTest.test_build_is_reproducible_and_runs` | Replaced in plan group 6: CI builds each released file twice and compares. |

### `test_config.py`

| Python | Go |
|---|---|
| `SliceConfigTest.test_slice_config_passes` | `TestAccepted` `TestProblems` |
| `SliceConfigTest.test_unknown_top_level_key_fails` | `TestAccepted` `TestProblems` |
| `SliceConfigTest.test_unknown_nested_key_fails` | `TestAccepted` `TestProblems` |
| `SliceConfigTest.test_unknown_enum_fails` | `TestAccepted` `TestProblems` |
| `SliceConfigTest.test_version_must_be_1` | `TestAccepted` `TestProblems` |
| `SliceConfigTest.test_missing_required_key` | `TestAccepted` `TestProblems` |
| `SliceConfigTest.test_bool_is_not_int` | `TestAccepted` `TestProblems` |
| `SliceConfigTest.test_regex_must_compile` | `TestAccepted` `TestProblems` |
| `SliceConfigTest.test_key_pattern_must_compile` | `TestAccepted` `TestProblems` |
| `NullsAndEnabledTest.test_null_required_allowed_while_disabled` | `TestNullsWhileDisabled` `TestProblems` |
| `NullsAndEnabledTest.test_null_required_fails_once_enabled` | `TestNullsWhileDisabled` `TestProblems` |
| `NullsAndEnabledTest.test_null_optional_fails` | `TestNullsWhileDisabled` `TestProblems` |
| `NullsAndEnabledTest.test_missing_enabled_counts_as_false` | `TestNullsWhileDisabled` `TestProblems` |
| `NullsAndEnabledTest.test_enabled_needs_init_block` | `TestNullsWhileDisabled` `TestProblems` |
| `NullsAndEnabledTest.test_disabled_without_init_block_is_fine` | `TestNullsWhileDisabled` `TestProblems` |
| `NullsAndEnabledTest.test_shipped_block_is_pinned` | `TestTheShippedBlockIsPinnedAndPassesItsOwnChecks` |
| `NullsAndEnabledTest.test_shipped_block_passes_its_own_checks` | `TestTheShippedBlockIsPinnedAndPassesItsOwnChecks` |
| `TrackerTest.test_github_issues_needs_repo_not_site` | `TestProblems` `TestAccepted` |
| `TrackerTest.test_jira_needs_https_site` | `TestProblems` `TestAccepted` |
| `TrackerTest.test_every_state_mapped` | `TestProblems` `TestAccepted` |
| `TrackerTest.test_github_does_not_map_backlog_or_done` | `TestProblems` `TestAccepted` |
| `TrackerTest.test_test_state_needed_only_when_test_phase_on` | `TestProblems` `TestAccepted` |
| `TrackerTest.test_no_two_states_share_a_label` | `TestProblems` `TestAccepted` |
| `TrackerTest.test_unknown_state` | `TestProblems` `TestAccepted` |
| `TrackerTest.test_comment_authors` | `TestProblems` `TestAccepted` |
| `TrackerTest.test_identities_numeric_and_one_to_one` | `TestProblems` `TestAccepted` |
| `GatesTest.test_approver_grammar` | `TestProblems` |
| `GatesTest.test_four_eyes_false_needs_risk_acceptance` | `TestProblems` |
| `GatesTest.test_readiness_file_under_dod` | `TestReadinessFileMessage` |
| `FrameworkTest.test_install_field_refused` | `TestProblems` `TestBadPromptsAndTools` |
| `FrameworkTest.test_floating_version_refused` | `TestProblems` `TestBadPromptsAndTools` |
| `FrameworkTest.test_enabled_framework_without_block_fails` | `TestProblems` `TestBadPromptsAndTools` |
| `FrameworkTest.test_default_must_be_enabled` | `TestProblems` `TestBadPromptsAndTools` |
| `FrameworkTest.test_change_re_needs_one_group` | `TestProblems` `TestBadPromptsAndTools` |
| `FrameworkTest.test_prompt_placeholders` | `TestProblems` `TestBadPromptsAndTools` |
| `FrameworkTest.test_tool_entries` | `TestProblems` `TestBadPromptsAndTools` |
| `FrameworkTest.test_relative_file_names` | `TestProblems` `TestBadPromptsAndTools` |
| `ReviewFindingsTest.test_regex_overflow_and_recursion_do_not_crash` | `TestProblems` `TestBadPromptsAndTools` |
| `ReviewFindingsTest.test_nulls_anywhere_fail_once_enabled` | `TestProblems` `TestBadPromptsAndTools` |
| `ReviewFindingsTest.test_tool_program_must_be_bare_name` | `TestProblems` `TestBadPromptsAndTools` |
| `ReviewFindingsTest.test_tool_may_not_run_test_command` | `TestProblems` `TestBadPromptsAndTools` |
| `ReviewFindingsTest.test_default_framework_enum_always_checked` | `TestProblems` `TestBadPromptsAndTools` |
| `ReviewFindingsTest.test_framework_env_merges_and_keeps_shipped` | `TestProblems` `TestBadPromptsAndTools` |
| `EnvRulesTest.test_shipped_env_rule_cannot_be_loosened` | `TestProblems` `TestBadPromptsAndTools` |
| `EnvRulesTest.test_adding_env_rules_is_fine` | `TestProblems` `TestBadPromptsAndTools` |
| `EnvRulesTest.test_framework_env_cannot_set_forbidden_variable` | `TestProblems` `TestBadPromptsAndTools` |
| `EnvRulesTest.test_forbidden_env_values` | `TestProblems` `TestBadPromptsAndTools` |
| `EnvRulesTest.test_framework_forbidden_env_conflict` | `TestProblems` `TestBadPromptsAndTools` |
| `DodCheckTest.test_missing_dod_file` | `TestDodFiles` |
| `DodCheckTest.test_bad_dod_file` | `TestDodFiles` |
| `DodCheckTest.test_symlinked_dod_file` | `TestDodFiles` |
| `DesignExampleTest.test_design_example_fails_only_on_placeholders_and_missing_blocks` | `TestDesignExample` |
| `DesignExampleTest.test_shipped_lists_match_design_example` | `TestDesignExample` `TestDesignExampleNamesEveryState` |
| `EffectiveTest.test_defaults_and_sources` | `TestEffective` |
| `EffectiveTest.test_intent_approvers_default_to_gate1_actors` | `TestEffective` |
| `EffectiveTest.test_lists_only_grow` | `TestEffective` |
| `EffectiveTest.test_effective_does_not_change_input` | `TestEffective` |
| `InitProblemsTest.test_complete` | `TestInitProblems` |
| `InitProblemsTest.test_missing_assessment` | `TestInitProblems` |
| `InitProblemsTest.test_nulls_block_completion` | `TestInitProblems` |
| `InitProblemsTest.test_missing_config` | `TestInitProblems` |

### `test_failure.py`

| Python | Go |
|---|---|
| `FailureJobTest.test_check_failed_stops` | `TestFailureExitTable` |
| `FailureJobTest.test_tests_failed_go_to_build_failed` | `TestFailureTestsFailedGoToBuildFailed` |
| `FailureJobTest.test_unfinished_job_is_a_crash` | `TestFailureAnUnfinishedJobIsACrash` |
| `FailureJobTest.test_no_failed_code_with_a_run_key_is_a_crash` | `TestFailureNoFailedCodeWithARunKeyIsACrash` |
| `FailureJobTest.test_an_ignored_trigger_stays_silent` | `TestFailureSilentCases` |
| `FailureJobTest.test_silent_codes` | `TestFailureSilentCases` |
| `FailureJobTest.test_no_run_key_posts_nothing` | `TestFailureSilentCases` |
| `FailureJobTest.test_an_older_stop_does_not_hide_a_crash` | `TestFailureOtherMarkersDoNotHideACrash` |
| `FailureJobTest.test_a_result_of_this_run_is_enough` | `TestFailureAResultOfThisRunIsEnough` |
| `FailureJobTest.test_without_an_own_start_the_stop_is_posted` | `TestFailureOtherMarkersDoNotHideACrash` `TestFailureABadRunValueCountsNoResult` |
| `FailureJobTest.test_only_an_unedited_bot_result_of_this_run_key_counts` | `TestFailureOtherMarkersDoNotHideACrash` |
| `FailureJobTest.test_result_already_posted` | `TestFailureAResultOfThisRunIsEnough` |
| `FailureJobTest.test_moved_away_ends_in_stopped` | `TestFailureItMovesFromAnyState` |
| `FailureJobTest.test_the_label_is_added_first` | `TestFailureATerminalStopAddsTheLabelFirst` |
| `FailureJobTest.test_a_failed_label_add_still_posts_the_stop` | `TestFailureAFailedLabelAddStillPostsTheStop` |
| `FailureJobTest.test_build_failed_leaves_a_stopped_ticket_alone` | `TestFailureBuildFailedLeavesAStoppedTicketAlone` |
| `FailureJobTest.test_bad_inputs` | `TestFailureBadInputs` |
| `FailureJobTest.test_failure_inputs_only_in_failure_job` | `TestCheckFailureInputsOnlyInTheFailureJob` |
| `FailureJobTest.test_first_failure_order` | `TestFirstFailureInJobOrder` |

### `test_fetch.py`

| Python | Go |
|---|---|
| `BuildTest.test_spec_phase_keeps_all_authorized_comments` | `TestGoldenFetchCases` (golden replay of this call) |
| `BuildTest.test_plan_phase_only_after_gate3` | `TestGoldenFetchCases` (golden replay of this call) |
| `BuildTest.test_build_uses_last_matching_gate4` | `TestGoldenFetchCases` (golden replay of this call) |
| `BuildTest.test_missing_or_edited_or_foreign_approval_fails` | `TestGoldenFetchCases` (golden replay of this call) |
| `BuildTest.test_ticket_changed` | `TestGoldenFetchCases` (golden replay of this call) |
| `BuildTest.test_crlf_only_change_is_same_hash` | `TestGoldenFetchCases` (golden replay of this call) |
| `BuildTest.test_closed_or_other_issue` | `TestGoldenFetchCases` (golden replay of this call) |
| `BuildTest.test_edited_person_comment_is_kept_and_flagged` | `TestGoldenFetchCases` (golden replay of this call) |
| `BuildTest.test_edited_bot_comment_dropped` | `TestGoldenFetchCases` (golden replay of this call) |
| `BuildTest.test_bot_id_with_user_kind_is_not_the_bot` | `TestGoldenFetchCases` (golden replay of this call) |
| `BuildTest.test_codeowners_from_authors_file` | `TestGoldenFetchCases` (golden replay of this call) |
| `BuildTest.test_comment_edited_after_the_gate_is_kept` | `TestGoldenFetchCases` (golden replay of this call) |
| `BuildTest.test_group_named_write_does_not_meet_the_write_set` | `TestAGroupDoesNotMeetTheBuiltInSetOfItsName` |
| `BuildTest.test_malformed_authors_file_is_exit_3` | `TestFetchBrokenAuthorsFile` |
| `BuildTest.test_too_many_comments` | `TestGoldenFetchCases` (golden replay of this call) |
| `CommandTest.test_writes_both_files` | `TestFetchWritesTicketAndComments` |
| `CommandTest.test_refuses_foreign_secret` | `TestFetchJobSecretOfAnotherJobAborts` |
| `CommandTest.test_refuses_unknown_env` | `TestFetchUnexpectedSecretAbortsBeforeAnyCall` |
| `CommandTest.test_missing_token` | `TestFetchNoToken` |
| `CommandTest.test_bad_guard_file` | `TestFetchBrokenGuardFile` |
| `CommandTest.test_bad_authors_file` | `TestFetchBrokenAuthorsFile` |
| `CommandTest.test_transport_error_is_exit_5` | `TestFetchTrackerErrorIsATransportError` |
| `CommandTest.test_init_incomplete` | `TestFetchInitGateAndConfig` |
| `CommandTest.test_cli_route` | `TestFetchWritesTicketAndComments` |

### `test_github_host.py`

| Python | Go |
|---|---|
| `BranchTest.test_branch_head` | `TestHostBranchHead` |
| `BranchTest.test_missing_branch_is_none` | `TestHostBranchHead` |
| `BranchTest.test_ref_for_other_branch_refused` | `TestHostBranchHead` |
| `BranchTest.test_forbidden_raises` | `TestGitHubHostAForbiddenBranchIsAnError` |
| `BranchTest.test_bad_branch_names` | `TestHostBranchHead` |
| `BranchTest.test_default_branch_head` | `TestHostDefaultBranchHead` |
| `BranchTest.test_default_branch_without_head` | `TestHostDefaultBranchHead` |
| `TarballTest.test_download_via_codeload` | `TestDownloadTarballFromCodeloadWithoutTheToken` |
| `TarballTest.test_redirect_to_other_host_refused` | `TestDownloadOtherHostsAreRefused` |
| `TarballTest.test_redirect_to_http_refused` | `TestDownloadOtherHostsAreRefused` |
| `TarballTest.test_size_cap` | `TestDownloadRefusedLeavesNoFile` `TestDownloadStreamedOverTheCap` |
| `TarballTest.test_not_a_tar` | `TestDownloadRefusedLeavesNoFile` |
| `TarballTest.test_needs_full_sha` | `TestDownloadFullSHAOnly` |
| `PullTest.test_get_pull` | `TestHostPulls` |
| `PullTest.test_merged_pull` | `TestHostPulls` |
| `PullTest.test_merged_flag_disagreeing_refused` | `TestHostPulls` |
| `PullTest.test_pulls_for_head_drops_forks` | `TestHostPullsForHeadDropsForks` |
| `PullTest.test_reviews` | `TestHostReviews` `TestGitHubHostReviewStatesAndAuthors` |
| `PullTest.test_create_pull` | `TestHostCreatePull` |
| `PullTest.test_create_pull_not_retried` | `TestHostCreatePull` |
| `PullTest.test_create_pull_same_branch_refused` | `TestHostCreatePull` |
| `StatusTest.test_set_status_uses_configured_context` | `TestHostStatus` |
| `StatusTest.test_other_context` | `TestGitHubHostStatusUsesTheConfiguredContext` |
| `StatusTest.test_bad_inputs` | `TestHostStatus` |
| `PusherTest.test_pusher_is_open` | `TestHostPusherIsOpen` |

### `test_github_tracker.py`

| Python | Go |
|---|---|
| `IssueTest.test_get_issue` | `TestTrackerIssue` |
| `IssueTest.test_edited_issue_by_deleted_author` | `TestTrackerEditedIssueAndRefusals` |
| `IssueTest.test_not_found` | `TestTrackerEditedIssueAndRefusals` |
| `IssueTest.test_number_mismatch_refused` | `TestTrackerEditedIssueAndRefusals` |
| `IssueTest.test_too_many_labels` | `TestTrackerEditedIssueAndRefusals` |
| `IssueTest.test_bad_number` | `TestTrackerBadInputsSendNothing` |
| `IssueTest.test_bad_repo` | `TestTrackerBadInputsSendNothing` |
| `IssueTest.test_shape_error_is_transport` | `TestTrackerEditedIssueAndRefusals` |
| `CommentTest.test_two_pages_in_order` | `TestTrackerCommentsOverTwoPages` |
| `CommentTest.test_person_bot_edited_ghost` | `TestGitHubCommentAuthorsAndEdits` |
| `CommentTest.test_updated_differs_counts_as_edited` | `TestGitHubCommentAuthorsAndEdits` |
| `CommentTest.test_page_cap` | `TestTrackerCommentsOverTwoPages` |
| `LabelEventTest.test_only_label_events_sorted` | `TestTrackerLabelEvents` `TestGitHubLabelEventActors` |
| `LabelEventTest.test_actors_and_actions` | `TestTrackerLabelEvents` `TestGitHubLabelEventActors` |
| `LabelEventTest.test_404` | `TestGitHubAMissingTimelineIsAnError` |
| `MembershipTest.test_active` | `TestTrackerTeamMembership` |
| `MembershipTest.test_pending_is_no` | `TestTrackerTeamMembership` |
| `MembershipTest.test_404_after_visible_team_is_no` | `TestTrackerTeamThatCannotBeRead` |
| `MembershipTest.test_invisible_team_cannot_tell` | `TestTrackerTeamThatCannotBeRead` |
| `MembershipTest.test_403_cannot_tell` | `TestTrackerTeamThatCannotBeRead` |
| `MembershipTest.test_expect_id_matches` | `TestTrackerTeamMembership` |
| `MembershipTest.test_expect_id_renamed_login_cannot_tell` | `TestTrackerTeamMembership` |
| `MembershipTest.test_expect_id_user_gone_cannot_tell` | `TestTrackerTeamMembership` |
| `MembershipTest.test_bad_names` | `TestTrackerBadInputsSendNothing` |
| `PermissionTest.test_triage_is_yes_although_legacy_says_read` | `TestTrackerUserPermission` |
| `PermissionTest.test_read_is_no` | `TestTrackerUserPermission` |
| `PermissionTest.test_custom_read_cannot_tell` | `TestTrackerUserPermission` |
| `PermissionTest.test_custom_write_is_yes` | `TestTrackerUserPermission` |
| `PermissionTest.test_403_and_404_cannot_tell` | `TestTrackerUserPermission` |
| `PermissionTest.test_renamed_login_cannot_tell` | `TestTrackerUserPermission` |
| `PermissionTest.test_server_error_still_raises` | `TestTrackerUserPermission` |
| `WriteTest.test_add_label` | `TestTrackerLabels` |
| `WriteTest.test_add_label_retried_on_502` | `TestTrackerLabels` |
| `WriteTest.test_remove_label_encodes_name` | `TestTrackerLabels` |
| `WriteTest.test_remove_missing_label` | `TestTrackerLabels` |
| `WriteTest.test_label_name_checked` | `TestTrackerBadInputsSendNothing` |
| `WriteTest.test_add_comment` | `TestTrackerCommentIsPostedOnce` |
| `WriteTest.test_add_comment_not_retried` | `TestTrackerCommentIsPostedOnce` |
| `WriteTest.test_add_comment_forbidden` | `TestGitHubACommentThatIsForbidden` |

### `test_gitrepo.py`

| Python | Go |
|---|---|
| `GitRepoTest.test_reads` | `TestMirror` |
| `GitRepoTest.test_commit_and_push_with_lease` | `TestMirror` |
| `GitRepoTest.test_new_branch_lease` | `TestMirror` |
| `GitRepoTest.test_never_pushes_other_branches` | `TestMirror` |
| `GitRepoTest.test_bad_patch_is_an_error` | `TestMirror` |
| `GitRepoTest.test_remote_must_be_https` | `TestMirror` |
| `GitRepoTest.test_token_not_in_argv` | `TestToken` `TestGuardGitGetsTheTokenAsAHeaderOnly` |

### `test_go_shipped.py`

| Python | Go |
|---|---|
| `GoShippedTest.test_the_script_follows_no_link` | Python only: it compares the Go copy with the Python source. Plan group 4 makes `internal/shipped` the source. |
| `GoShippedTest.test_go_copy_is_current` | Python only: it compares the Go copy with the Python source. Plan group 4 makes `internal/shipped` the source. |

### `test_guard.py`

| Python | Go |
|---|---|
| `StopSurvivesCommentChangesTest.test_intact_edited_and_deleted_stop_comment` | `TestGoldenGuardCases` (golden replay of this call) |
| `StopSurvivesCommentChangesTest.test_a_stop_by_hand_holds` | `TestGoldenGuardCases` (golden replay of this call) |
| `StopSurvivesCommentChangesTest.test_gate1_reset_ends_it` | `TestGoldenGuardCases` (golden replay of this call) |
| `StopSurvivesCommentChangesTest.test_order_counts_not_the_second` | `TestGoldenGuardCases` (golden replay of this call) |
| `StopSurvivesCommentChangesTest.test_edited_bot_comment_without_marker` | `TestGoldenGuardCases` (golden replay of this call) |
| `StopSurvivesCommentChangesTest.test_a_label_in_another_case_is_the_same_label` | `TestGoldenGuardCases` (golden replay of this call) |
| `StopSurvivesCommentChangesTest.test_a_reset_with_a_label_in_another_case` | `TestGoldenGuardCases` (golden replay of this call) |
| `StopSurvivesCommentChangesTest.test_a_closed_ticket_gets_no_stop_for_an_unknown_label` | `TestGoldenGuardCases` (golden replay of this call) |
| `StopSurvivesCommentChangesTest.test_history_comes_before_an_unknown_label` | `TestGoldenGuardCases` (golden replay of this call) |
| `StopSurvivesCommentChangesTest.test_reverify_sees_the_history` | `TestGoldenGuardCases` (golden replay of this call) |
| `BasicsTest.test_disabled_is_ignored` | `TestGoldenGuardCases` (golden replay of this call) |
| `BasicsTest.test_wrong_ref_refused_without_post` | `TestGoldenGuardCases` (golden replay of this call) |
| `BasicsTest.test_bad_key` | `TestGoldenGuardCases` (golden replay of this call) |
| `BasicsTest.test_closed_and_stopped_and_backlog_ignored` | `TestGoldenGuardCases` (golden replay of this call) |
| `BasicsTest.test_unknown_factory_label` | `TestGoldenGuardCases` (golden replay of this call) |
| `BasicsTest.test_label_mix` | `TestGoldenGuardCases` (golden replay of this call) |
| `BasicsTest.test_change_name` | `TestGoldenSmallCases` (generated `change_name` cases) |
| `Gate1Test.test_pass` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate1Test.test_markers_render` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate1Test.test_actor_not_allowed` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate1Test.test_bot_cannot_pass` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate1Test.test_reporter_not_allowed` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate1Test.test_group_actor_resolved_from_snapshot` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate1Test.test_ticket_changed_after_gate1` | `TestGoldenGuardCases` (golden replay of this call) |
| `IntentPhaseTest.test_live_lock_ignored` | `TestGoldenGuardCases` (golden replay of this call) |
| `IntentPhaseTest.test_expired_start_reruns` | `TestGoldenGuardCases` (golden replay of this call) |
| `IntentPhaseTest.test_finish_move_after_result` | `TestGoldenGuardCases` (golden replay of this call) |
| `IntentPhaseTest.test_waiting_resumes_on_comment` | `TestGoldenGuardCases` (golden replay of this call) |
| `IntentPhaseTest.test_comment_by_non_author_ignored` | `TestGoldenGuardCases` (golden replay of this call) |
| `IntentPhaseTest.test_review_comment_sends_back` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate2Test.test_manual_pass` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate2Test.test_non_approver` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate2Test.test_comment_between_marker_and_move_voids` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate2Test.test_head_moved` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate2Test.test_hash_mismatch` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate2Test.test_intent_commit_with_extra_file` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate2Test.test_base_not_on_default_branch` | `TestGoldenGuardCases` (golden replay of this call) |
| `AutoGate2Test.test_pass` | `TestGoldenGuardCases` (golden replay of this call) |
| `AutoGate2Test.test_gate1_actor_not_intent_approver` | `TestGoldenGuardCases` (golden replay of this call) |
| `AutoGate2Test.test_comment_after_gate1` | `TestGoldenGuardCases` (golden replay of this call) |
| `AutoGate2Test.test_description_edited` | `TestGoldenGuardCases` (golden replay of this call) |
| `AutoGate2Test.test_not_ready` | `TestGoldenGuardCases` (golden replay of this call) |
| `AutoGate2Test.test_drafted_intent_cannot_auto_pass` | `TestGoldenGuardCases` (golden replay of this call) |
| `AutoGate2Test.test_publish_result_finishes_move_to_spec` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate3And4Test.test_gate3_pass` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate3And4Test.test_gate3_wrong_actor` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate3And4Test.test_gate3_needs_review_state` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate3And4Test.test_spec_commit_adds_plan_file` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate3And4Test.test_gate4_pass` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate3And4Test.test_gate4_four_eyes` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate3And4Test.test_gate4_four_eyes_off` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate3And4Test.test_gate4_gate1_actor_is_not_plan_approver` | `TestGoldenGuardCases` (golden replay of this call) |
| `Gate3And4Test.test_gate_move_in_progress_two_labels` | `TestGoldenGuardCases` (golden replay of this call) |
| `OtherRowsTest.test_edited_bot_marker` | `TestGoldenGuardCases` (golden replay of this call) |
| `OtherRowsTest.test_bot_marker_for_other_key` | `TestGoldenGuardCases` (golden replay of this call) |
| `OtherRowsTest.test_fake_bot_marker_from_person_ignored` | `TestGoldenGuardCases` (golden replay of this call) |
| `OtherRowsTest.test_cap_reached` | `TestGoldenGuardCases` (golden replay of this call) |
| `OtherRowsTest.test_stop_marker_then_reset` | `TestGoldenGuardCases` (golden replay of this call) |
| `OtherRowsTest.test_moves_before_reset_do_not_count` | `TestGoldenGuardCases` (golden replay of this call) |
| `OtherRowsTest.test_reset_by_non_gate1_actor_does_not_count` | `TestGoldenGuardCases` (golden replay of this call) |
| `OtherRowsTest.test_gate1_body_edited_after_move` | `TestGoldenGuardCases` (golden replay of this call) |
| `OtherRowsTest.test_edited_comment_counts_at_edit_time` | `TestGoldenGuardCases` (golden replay of this call) |
| `OtherRowsTest.test_malformed_marker_comment_still_counts` | `TestGoldenGuardCases` (golden replay of this call) |
| `OtherRowsTest.test_code_review` | `TestGoldenGuardCases` (golden replay of this call) |
| `OtherRowsTest.test_state_without_gate1` | `TestGoldenGuardCases` (golden replay of this call) |
| `OtherRowsTest.test_decide_never_raises_on_odd_comments` | `TestGoldenGuardCases` (golden replay of this call) |
| `ReverifyTest.test_clean` | `TestGoldenGuardCases` (golden replay of this call) |
| `ReverifyTest.test_new_comment_is_fine` | `TestGoldenGuardCases` (golden replay of this call) |
| `ReverifyTest.test_ticket_edited` | `TestGoldenGuardCases` (golden replay of this call) |
| `ReverifyTest.test_moved_away` | `TestGoldenGuardCases` (golden replay of this call) |
| `ReverifyTest.test_result_already_posted` | `TestGoldenGuardCases` (golden replay of this call) |
| `ReverifyTest.test_other_run` | `TestGoldenGuardCases` (golden replay of this call) |
| `ReverifyTest.test_field_tampering` | `TestGoldenGuardCases` (golden replay of this call) |
| `ReverifyTest.test_branch_moved` | `TestGoldenGuardCases` (golden replay of this call) |
| `ReverifyTest.test_kill_switch` | `TestGoldenGuardCases` (golden replay of this call) |
| `ReviewFindingsTest.test_stranger_move_into_working_state_stops` | `TestGoldenGuardCases` (golden replay of this call) |
| `ReviewFindingsTest.test_approver_moving_again_later_stops` | `TestGoldenGuardCases` (golden replay of this call) |
| `ReviewFindingsTest.test_rerun_from_review_keeps_working` | `TestGoldenGuardCases` (golden replay of this call) |
| `ReviewFindingsTest.test_rerun_from_review_checks_the_chain` | `TestGoldenGuardCases` (golden replay of this call) |
| `ReviewFindingsTest.test_comment_edited_after_the_move_still_voids_it` | `TestGoldenGuardCases` (golden replay of this call) |
| `ReviewFindingsTest.test_void_move_with_live_run_only_moves_back` | `TestGoldenGuardCases` (golden replay of this call) |
| `ReviewFindingsTest.test_build_failed_resumes` | `TestGoldenGuardCases` (golden replay of this call) |
| `ReviewFindingsTest.test_cap_does_not_stop_an_ignored_trigger` | `TestGoldenGuardCases` (golden replay of this call) |
| `ReviewFindingsTest.test_other_bot_cannot_auto_pass_gate2` | `TestGoldenGuardCases` (golden replay of this call) |

### `test_guard_cmd.py`

| Python | Go |
|---|---|
| `GuardCommandTest.test_gate1_run` | `TestGuardGate1StartsAnIntentRun` |
| `GuardCommandTest.test_refusal_posts_stop_and_moves` | `TestGuardActorNotAllowedStopsTheTicket` |
| `GuardCommandTest.test_bad_key_refused_before_any_read` | `TestGuardBadKeyIsRefusedBeforeAnyCall` |
| `GuardCommandTest.test_wrong_job_secret` | `TestGuardSecretOfAnotherJobAborts` |
| `EffectsTest.test_comment_body` | `TestGuardActorNotAllowedStopsTheTicket` |
| `EffectsTest.test_transition_refuses_wrong_source` | `TestSetStateExpectsItsSourceAndKeepsOtherLabels` |
| `EffectsTest.test_keeps_other_labels` | `TestSetStateExpectsItsSourceAndKeepsOtherLabels` |

### `test_http.py`

| Python | Go |
|---|---|
| `LinkHeaderTimeTest.test_many_open_brackets_take_linear_time` | `TestManyOpenBracketsTakeLinearTime` |
| `ClientSetupTest.test_refuses_plain_http_base` | `TestClientRefusesABaseOrAToken` |
| `ClientSetupTest.test_refuses_token_with_newline` | `TestClientRefusesABaseOrAToken` |
| `ClientSetupTest.test_refuses_empty_token` | `TestClientRefusesABaseOrAToken` |
| `ClientSetupTest.test_repr_hides_token` | `TestNoPrintShowsTheToken` `TestAClientValueDoesNotPrintTheToken` |
| `ClientSetupTest.test_errors_exit_5` | `TestStatusKinds` |
| `RequestTest.test_get_sends_headers` | `TestClientHeaders` `TestTheLogNamesEachRequestAndNoEchoedToken` |
| `RequestTest.test_absolute_url_on_other_host_refused` | `TestClientAPathMustStartWithOneSlash` |
| `RequestTest.test_absolute_http_url_refused` | `TestClientAPathMustStartWithOneSlash` |
| `RequestTest.test_path_must_be_absolute` | `TestClientAPathMustStartWithOneSlash` |
| `RequestTest.test_404_is_not_found` | `TestClientStatuses` |
| `RequestTest.test_403_is_access_denied` | `TestClientStatuses` |
| `RequestTest.test_401_is_plain_transport_error` | `TestClientStatuses` |
| `RequestTest.test_204_gives_none` | `TestClientStatuses` |
| `RetryTest.test_502_then_success` | `TestRetries` `TestClientWaitsFromHeaders` |
| `RetryTest.test_502_gives_up_after_attempts` | `TestRetries` `TestClientWaitsFromHeaders` |
| `RetryTest.test_post_not_retried_on_502` | `TestRetries` `TestClientWaitsFromHeaders` |
| `RetryTest.test_post_retried_on_429` | `TestRetries` `TestClientWaitsFromHeaders` |
| `RetryTest.test_429_retry_after_seconds` | `TestRetries` `TestClientWaitsFromHeaders` |
| `RetryTest.test_retry_after_http_date` | `TestRetries` `TestClientWaitsFromHeaders` |
| `RetryTest.test_retry_after_over_cap_fails_fast` | `TestClientWaitOverTheCapFailsAtOnce` |
| `RetryTest.test_primary_rate_limit_403_waits_for_reset` | `TestRetries` `TestClientWaitsFromHeaders` |
| `RetryTest.test_rate_limit_reset_far_away_fails` | `TestClientWaitOverTheCapFailsAtOnce` |
| `RetryTest.test_secondary_rate_limit_403_with_retry_after` | `TestRetries` `TestClientWaitsFromHeaders` |
| `RetryTest.test_wait_budget` | `TestWaitBudget` `TestClientWaitBudget` |
| `RetryTest.test_connection_error_retried_for_get` | `TestRetries` `TestClientWaitsFromHeaders` |
| `RetryTest.test_connection_error_not_retried_for_post` | `TestRetries` `TestClientWaitsFromHeaders` |
| `BodyTest.test_content_length_over_cap` | `TestBodies` `TestClientSizeCaps` `TestClientBadJSON` |
| `BodyTest.test_streamed_body_over_cap` | `TestBodies` `TestClientSizeCaps` `TestClientBadJSON` |
| `BodyTest.test_body_under_cap_parses` | `TestBodies` `TestClientSizeCaps` `TestClientBadJSON` |
| `BodyTest.test_duplicate_key_refused` | `TestBodies` `TestClientSizeCaps` `TestClientBadJSON` |
| `BodyTest.test_truncated_json_refused` | `TestBodies` `TestClientSizeCaps` `TestClientBadJSON` |
| `BodyTest.test_non_utf8_refused` | `TestBodies` `TestClientSizeCaps` `TestClientBadJSON` |
| `BodyTest.test_read_error_is_transport_error` | `TestAReadThatFailsIsATransportError` |
| `PaginationTest.test_link_parser` | `TestLinkHeader` |
| `PaginationTest.test_follows_next` | `TestPaginationFollowsNext` `TestPaginationPageCapAndShape` |
| `PaginationTest.test_next_on_other_host_refused` | `TestPaginationANextLinkElsewhereIsRefused` |
| `PaginationTest.test_max_pages` | `TestPaginationFollowsNext` `TestPaginationPageCapAndShape` |
| `PaginationTest.test_page_must_be_list` | `TestPaginationFollowsNext` `TestPaginationPageCapAndShape` |
| `RedirectTest.test_same_host_redirect_followed` | `TestRedirectSameHostKeepsTheToken` |
| `RedirectTest.test_cross_host_redirect_refused_for_json` | `TestRedirects` `TestRedirectRefusedTargets` |
| `RedirectTest.test_post_redirect_refused` | `TestRedirectAPostIsNeverRedirected` |
| `RedirectTest.test_redirect_loop` | `TestRedirectLoopAndMissingLocation` |
| `RedirectTest.test_redirect_with_bad_port_or_userinfo_refused` | `TestRedirects` `TestRedirectRefusedTargets` |
| `RedirectTest.test_redirect_to_http_refused` | `TestRedirects` `TestRedirectRefusedTargets` |
| `GraphQLTest.test_not_found` | `TestGraphQLErrors` |
| `GraphQLTest.test_forbidden` | `TestGraphQLErrors` |
| `GraphQLTest.test_other_error` | `TestGraphQLErrors` |
| `GraphQLTest.test_query_retried_on_502` | `TestGraphQLAQueryIsRetried` |
| `DownloadTest.test_gunzip_and_caps` | `TestDownload` `TestDownloadRefusedLeavesNoFile` |
| `DownloadTest.test_gzip_bomb_stops_at_cap` | `TestDownload` `TestDownloadRefusedLeavesNoFile` |
| `DownloadTest.test_compressed_over_cap` | `TestDownload` `TestDownloadRefusedLeavesNoFile` |
| `DownloadTest.test_not_gzip` | `TestDownload` `TestDownloadRefusedLeavesNoFile` |
| `DownloadTest.test_truncated_gzip` | `TestDownload` `TestDownloadRefusedLeavesNoFile` |
| `DownloadTest.test_trailing_data_after_gzip` | `TestDownload` `TestDownloadRefusedLeavesNoFile` |
| `SecretTest.test_token_never_leaks` | `TestTheTokenNeverPrints` `TestStatusKinds` `TestTheLogNamesEachRequestAndNoEchoedToken` |
| `SecretTest.test_wait_budget_after_connection_error_does_not_chain` | `TestClientWaitBudget` `TestTheTokenNeverPrints` |
| `SecretTest.test_graphql_error_message_redacted` | `TestTheTokenNeverPrints` `TestStatusKinds` `TestTheLogNamesEachRequestAndNoEchoedToken` |
| `SecretTest.test_token_not_sent_to_redirect_host` | `TestDownloadTarballFromCodeloadWithoutTheToken` |
| `ProxyTest.test_proxies_in_environment_are_ignored` | `TestNoProxy` `TestTheClientsOwnTransportUsesNoProxy` |
| `ProxyTest.test_proxy_listener_gets_no_connection` | `TestTheClientsOwnTransportUsesNoProxy` `TestRealTransport` |
| `ProxyTest.test_default_client_uses_urllib_transport` | `TestTheClientsOwnTransportUsesNoProxy` |
| `ProxyTest.test_transport_refuses_plain_http` | `TestRealTransport` |

### `test_init_doctor.py`

| Python | Go |
|---|---|
| `BlobsTest.test_reads_committed_files_only` | `TestBlobsReadCommittedFilesOnly` |
| `BlobsTest.test_a_stopped_listing_leaves_no_temp_folder` | `TestListingLimits` |
| `BlobsTest.test_repo_config_and_hooks_do_not_load` | `TestRepoConfigAndHooksDoNotLoad` `TestInitScanGitReadsNothingHostile` |
| `BlobsTest.test_head_from_packed_refs` | `TestHeadFromPackedRefs` |
| `BuildMatchTest.test_matching_that_backtracks_stops` | Python only: Go's regex engine does not backtrack, so matching needs no time limit (ADR-0038). |
| `AssessTest.test_healthy_repo` | `TestHealthyRepo` |
| `AssessTest.test_rules` | `TestAssessmentRules` |
| `AssessTest.test_report_is_deterministic` | `TestInitScanHealthyRepo` |
| `AssessTest.test_escapes_paths` | `TestEscape` `TestInitScanHostilePathsAreEscaped` |
| `InitTest.test_scan_asks_nothing` | `TestInitScanHealthyRepo` |
| `InitTest.test_ask_then_apply` | `TestAskThenApply` |
| `InitTest.test_unknown_answers_leave_nulls_and_no_init_block` | `TestUnknownAnswerLeavesNullAndNoInitBlock` |
| `InitTest.test_apply_refuses_changes` | `TestApplyRefusesChanges` |
| `InitTest.test_apply_refuses_a_symlinked_target` | `TestInitApplyATargetThatIsALinkOrAFolder` `TestInitApplyALinkedFolder` |
| `InitTest.test_apply_writes_through_no_planted_temp_link` | `TestApplyWritesThroughNoPlantedLink` |
| `InitTest.test_no_terminal` | `TestNoTerminalAndInvalidConfig` |
| `InitTest.test_existing_config_asks_only_nulls` | `TestExistingConfigAsksOnlyNulls` |
| `InitTest.test_existing_invalid_config` | `TestNoTerminalAndInvalidConfig` |
| `DoctorTest.test_local_checks_pass_and_host_checks_fail` | `TestLocalChecksPassAndHostChecksFail` |
| `DoctorTest.test_finds_problems` | `TestFindsProblems` |
| `DoctorTest.test_reads_committed_not_working_tree` | `TestReadsTheCommitNotTheWorkTree` |
| `DoctorTest.test_youtrack_needs_no_events_workflow` | `TestDoctorYouTrackNeedsNoEventsWorkflow` |
| `DoctorTest.test_codeowners_matching` | `TestCodeownersMatching` |

### `test_intake.py`

| Python | Go |
|---|---|
| `ExtractTest.test_finds_the_section` | `TestExtractSectionsAndRefusals` |
| `ExtractTest.test_section_runs_to_a_heading_of_same_or_higher_level` | `TestExtractSectionsAndRefusals` |
| `ExtractTest.test_headings_in_code_and_html_do_not_count` | `TestExtractSectionsAndRefusals` |
| `ExtractTest.test_refusals` | `TestExtractSectionsAndRefusals` |
| `DodAutoTest.test_pass` | `TestEvaluateAuto` |
| `DodAutoTest.test_failures` | `TestEvaluateAuto` |
| `AssessDocTest.test_ready_drops_reasons` | `TestAssessDocKeepsOnlyWhatTheVerdictAllows` |
| `AssessDocTest.test_no_questions_when_the_phase_asks_none` | `TestAssessDocKeepsOnlyWhatTheVerdictAllows` |

### `test_markers.py`

| Python | Go |
|---|---|
| `FormatParseTest.test_round_trip` | `TestRoundTrip` |
| `FormatParseTest.test_empty_list_is_dash` | `TestRoundTrip` |
| `FormatParseTest.test_percent_encoding` | `TestRoundTrip` |
| `FormatParseTest.test_canonical_encoding_only` | `TestRefused` |
| `FormatParseTest.test_scalar_dash_refused` | `TestRefused` |
| `FormatParseTest.test_key_change_actor_checked` | `TestRefused` |
| `FormatParseTest.test_list_items_with_commas` | `TestRoundTrip` |
| `FormatParseTest.test_reserved_dash_refused` | `TestRefused` |
| `FormatParseTest.test_build_pr_optional` | `TestRoundTrip` |
| `FormatParseTest.test_person_kind_has_no_run` | `TestRoundTrip` |
| `StrictParseTest.test_unknown_version` | `TestRefused` |
| `StrictParseTest.test_unknown_kind` | `TestRefused` |
| `StrictParseTest.test_missing_field` | `TestRefused` |
| `StrictParseTest.test_unknown_field` | `TestRefused` |
| `StrictParseTest.test_duplicate_field` | `TestRefused` |
| `StrictParseTest.test_bad_characters` | `TestRefused` |
| `StrictParseTest.test_field_formats` | `TestRefused` |
| `StrictParseTest.test_stop_reason_from_fixed_list` | `TestRefused` |
| `StrictParseTest.test_required_scalar_cannot_be_dash` | `TestRefused` |
| `StrictParseTest.test_whitespace` | `TestRefused` |
| `ExtractTest.test_last_line` | `TestExtract` |
| `ExtractTest.test_no_marker` | `TestExtract` |
| `ExtractTest.test_not_last` | `TestExtract` |
| `ExtractTest.test_two_markers` | `TestExtract` |
| `ExtractTest.test_indented` | `TestExtract` |
| `ExtractTest.test_crlf` | `TestExtract` |
| `HashTest.test_run_key` | `TestHashes` |
| `HashTest.test_ticket_hash_normalizes` | `TestHashes` |
| `HashTest.test_ticket_hash_no_unicode_normalization` | `TestHashes` |
| `HashTest.test_files_hash_order_independent` | `TestHashes` |
| `HashTest.test_files_hash_mode_matters` | `TestHashes` |
| `HashTest.test_files_hash_refuses_bad_input` | `TestHashes` |

### `test_proxy.py`

| Python | Go |
|---|---|
| `ProxyTest.test_forwards_with_real_key_and_streams` | `TestProxyForwardsTheCheckedBodyWithTheRealKey` |
| `ProxyTest.test_forwards_the_checked_body_not_the_raw_bytes` | `TestProxyForwardsTheCheckedBodyWithTheRealKey` |
| `ProxyTest.test_refusals` | `TestProxyRefusals` |
| `ProxyTest.test_a_url_source_is_refused` | `TestProxyOnlyInlineSources` |
| `ProxyTest.test_check_body_allows_claude_code_fields` | `TestCheckBody` |
| `CliTest.test_needs_the_real_token` | `TestProxyNeedsTheRealTokenAndAListenAddress` |
| `CliTest.test_listen` | `TestProxyNeedsTheRealTokenAndAListenAddress` |

### `test_publish.py`

| Python | Go |
|---|---|
| `PublishTest.test_spec_run_publishes` | `TestPublishATicketGoesFromIntentToPullRequest` |
| `PublishTest.test_ticket_edited_during_run_stops` | `TestPublishTicketEditedDuringTheRunStops` |
| `PublishTest.test_check_fails_again_at_publish` | `TestPublishTheChecksRunAgainWithTheOwnSecrets` |
| `PublishTest.test_questions` | `TestPublishQuestionsWaitAndPushNothing` |
| `PublishTest.test_lease_refuses_a_moved_branch` | `TestPublishAMovedBranchIsNotOverwritten` |
| `IntentCopyTest.test_copy_then_gate2_passes_by_itself` | `TestPublishATicketGoesFromIntentToPullRequest` |
| `IntentCopyTest.test_not_ready_waits` | `TestPublishNotReadyWaits` |
| `IntentCopyTest.test_ready_but_section_fails_is_refused` | `TestPublishReadyWithABadSectionIsRefused` |
| `IntentCopyTest.test_ready_without_a_call_fails_the_check` | `TestPublishTheIntentRunPassesTheChecksOfItsPhase` |
| `IntentCopyTest.test_intent_patch_is_refused` | `TestPublishTheIntentRunPassesTheChecksOfItsPhase` |

### `test_regexsubset.py`

| Python | Go |
|---|---|
| `SubsetTest.test_shipped_patterns_pass` | `TestShippedPatternsCompile` |
| `SubsetTest.test_accepted` | `TestProblemAccepts` |
| `SubsetTest.test_rejected` | `TestProblemRejects` |
| `SubsetTest.test_config_refuses_them` | `TestProblems` `TestConfigRuleCases` |

### `test_run_tests.py`

| Python | Go |
|---|---|
| `RunTestsTest.test_patch_makes_tests_pass` | `TestRunTestsThePatchMakesTheTestsPass` |
| `RunTestsTest.test_failing_twice_is_exit_6` | `TestRunTestsFailingTwiceIsExit6` |
| `RunTestsTest.test_flaky_passes_on_retry` | `TestRunTestsAFlakyTestPassesOnRetry` |
| `RunTestsTest.test_empty_patch_has_nothing_to_test` | `TestRunTestsAnEmptyPatchHasNothingToTest` |
| `RunTestsTest.test_trial_runs_the_repo_without_patch` | `TestRunTestsTrialRunsTheRepoWithoutAPatch` |
| `RunTestsTest.test_secrets_refused` | `TestRunTestsGatesOfTheCommand` |
| `RunTestsTest.test_only_build_runs` | `TestRunTestsGatesOfTheCommand` |
| `RunOnceTest.test_timeout_kills_the_group` | `TestATimeoutKillsTheGroup` |
| `RunOnceTest.test_missing_program` | `TestRunTestsAMissingProgramIs127` |

### `test_runfiles_env_dod.py`

| Python | Go |
|---|---|
| `GuardFileTest.test_valid` | `TestGuard` |
| `GuardFileTest.test_unknown_field` | `TestGuard` |
| `GuardFileTest.test_approver_only_plan_and_build` | `TestGuard` |
| `GuardFileTest.test_phase_needs_approved_commits` | `TestGuard` |
| `GuardFileTest.test_version` | `TestGuard` |
| `ResultFileTest.test_questions` | `TestResult` |
| `ResultFileTest.test_question_length_cap` | `TestResult` |
| `ResultFileTest.test_duplicate_ids` | `TestResult` |
| `ResultFileTest.test_kind_fields` | `TestResult` |
| `ResultFileTest.test_stop_is_not_an_agent_kind` | `TestResult` |
| `VerdictFileTest.test_ok_matches_failures` | `TestVerdictAndQA` |
| `QaFileTest.test_valid` | `TestVerdictAndQA` |
| `StrictJsonTest.test_duplicate_keys` | `TestParseRefuses` |
| `StrictJsonTest.test_nan` | `TestParseRefuses` |
| `StrictJsonTest.test_huge_numbers_and_depth` | `TestParseRefuses` |
| `StrictJsonTest.test_bad_json` | `TestParseRefuses` |
| `EnvCheckTest.test_agent_job` | `TestCheck` |
| `EnvCheckTest.test_wrong_secret_for_job` | `TestCheck` |
| `EnvCheckTest.test_extra_pipeline_variable` | `TestCheck` |
| `EnvCheckTest.test_secret_like_runner_variable` | `TestCheck` |
| `EnvCheckTest.test_no_wildcard_runner_variables` | `TestCheck` |
| `EnvCheckTest.test_child_env` | `TestChildEnv` |
| `DodTest.test_parse` | `TestParse` |
| `DodTest.test_errors` | `TestParseRefuses` |
| `HostedRunnerEnvTest.test_real_hosted_runner_env_passes` | `TestCheckARealHostedRunnerEnvironmentPasses` |
| `HostedRunnerEnvTest.test_versioned_pattern_is_narrow` | `TestCheck` |

### `test_snapshot.py`

| Python | Go |
|---|---|
| `SnapshotTest.test_build` | `TestGuardGate2ExportsTheApprovedCommit` `TestPublishATicketGoesFromIntentToPullRequest` |
| `SnapshotTest.test_no_branch` | `TestGuardGate1StartsAnIntentRun` |
| `SnapshotTest.test_group_resolution_binds_ids` | `TestGuardGroupsAndCodeownersResolveToAccountIDs` |
| `SnapshotTest.test_codeowners_parse` | `TestGoldenSetupProbe`, `TestGoldenSmallCases` (generated `codeowners` cases) |
| `SnapshotTest.test_authors_doc` | `TestGuardGroupsAndCodeownersResolveToAccountIDs` |

### `test_workflow.py`

| Python | Go |
|---|---|
| `RenderTest.test_templates_render_and_pass_the_lint` | `TestTemplatesRenderAndPassTheLint` |
| `RenderTest.test_bad_values_refused` | `TestBadAndMissingValuesAreRefused` |
| `RenderTest.test_missing_value_refused` | `TestBadAndMissingValuesAreRefused` |
| `RenderTest.test_job_limits_and_the_failure_condition` | `TestTheFactoryWorkflowKeepsItsShape` |
| `RenderTest.test_structure` | `TestTheFactoryWorkflowKeepsItsShape` |
| `LintTest.test_unpinned_action` | `TestWorkflowLintAnUnpinnedAction` |
| `LintTest.test_expression_in_run` | `TestWorkflowLintAnExpressionInRun` |
| `LintTest.test_wrong_secret_in_job` | `TestWorkflowLintASecretTheJobMayNotHold` |
| `LintTest.test_artifact_pattern_refused` | `TestWorkflowLintAnArtifactPattern` |
| `LintTest.test_wrong_environment` | `TestWorkflowLintAWrongEnvironment` |
| `LintTest.test_leftover_placeholder` | `TestWorkflowLintLeftoverPlaceholders` |
| `LintTest.test_warnings` | `TestWorkflowLintWarnings` |

### `test_youtrack_e2e.py`

| Python | Go |
|---|---|
| `YouTrackEndToEndTest.test_gate1_copy_gate2` | `TestYouTrackFromGate1ToGate2` |
| `YouTrackEndToEndTest.test_a_person_other_than_gate1_actors_is_refused` | `TestYouTrackGate1NeedsAPersonOfTheGroup` |
| `YouTrackEndToEndTest.test_the_bot_cannot_pass_gate1` | `TestYouTrackGate1NeedsAPersonOfTheGroup` |
| `YouTrackEndToEndTest.test_wrong_project_key_is_refused_before_any_call` | `TestYouTrackAKeyOfAnotherProjectIsRefusedBeforeAnyCall` |

### `test_youtrack_tracker.py`

| Python | Go |
|---|---|
| `ReadTest.test_issue` | `TestYouTrackIssue` |
| `ReadTest.test_never_edited_empty_field_and_resolved` | `TestYouTrackEmptyFieldAndResolved` |
| `ReadTest.test_missing_field_or_other_key_fails` | `TestYouTrackIssueRefusals` |
| `ReadTest.test_keys_are_checked_before_use` | `TestYouTrackIssueRefusals` |
| `ReadTest.test_field_history_as_label_events` | `TestYouTrackFieldHistoryAsLabelEvents` |
| `ReadTest.test_pages` | `TestYouTrackPages` |
| `ReadTest.test_comments` | `TestYouTrackComments` |
| `ReadTest.test_odd_user_ids_are_no_people` | `TestYouTrackOddUserIDsAreNoPeople` |
| `WriteTest.test_set_state_writes_the_field_by_name` | `TestYouTrackWrites` |
| `WriteTest.test_remove_a_value_it_does_not_hold` | `TestYouTrackWrites` |
| `WriteTest.test_add_comment` | `TestYouTrackCommentIsPostedOnce` |
| `ConfigTest.test_valid` | `TestYouTrackRefusals` |
| `ConfigTest.test_refusals` | `TestYouTrackRefusals` |
| `ConfigTest.test_keys` | `TestTrackerChoiceYouTrack` |
| `ConfigTest.test_make` | `TestTrackerChoiceYouTrack` |

## Differences Found

The Go outside-in tests also ran against the Python program. Five cases differ.

Two are Python quirks. The tests keep the Go behavior.

- `doctor` into a closed pipe: Python exits 120 at its last flush. Go exits 1.
- `init` with an answer that is not UTF-8: Python leaves an empty `drafts/*.tmp` file. Go leaves no file.

Three are differences on purpose. Go refuses what it cannot do safely (ticket #41).

- `init` with a relative or empty `HOME`: Go refuses.
- `init` with a regex answer outside the shared regex subset: Go asks again (ADR-0038).
- A link planted next to the draft: Go writes through a temp file with a random name.
