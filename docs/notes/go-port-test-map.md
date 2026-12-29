# Go Port Test Map

Every Python test and its Go twin, or the reason it has none. Ticket #42, plan groups 1 and 2.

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

Compares Python and Go. Plan group 3 freezes its cases as golden files.

- `GuardParityTest.test_recorded_unit_test_cases`
- `GuardParityTest.test_random_histories`
- `GuardParityTest.test_small_functions`

### `test_parity.py`

Compares Python and Go. Plan group 3 freezes its cases as golden files.

- `ParityTest.test_python_and_go_answer_alike`

### `test_setup_parity.py`

Compares Python and Go. Plan group 3 freezes its cases as golden files.

- `ProbeParityTest.test_unified_diff`
- `ProbeParityTest.test_codeowners`
- `ProbeParityTest.test_first_mismatch`
- `ProbeParityTest.test_lint`
- `ProbeParityTest.test_render`
- `ProbeParityTest.test_escape`
- `ProgramParityTest.test_scan_and_doctor`
- `ProgramParityTest.test_ask_and_apply`
- `ProgramParityTest.test_go_refuses_what_it_cannot_do_safely`
