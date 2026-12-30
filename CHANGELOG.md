# Changelog

## [1.4.1](https://github.com/Caputchin/terraform-provider-caputchin/compare/v1.4.0...v1.4.1) (2026-12-30)


### Bug Fixes

* **site:** describe the wrong-secret result of the setup check ([0ab40f5](https://github.com/Caputchin/terraform-provider-caputchin/commit/0ab40f5a6458f23da67114163a825328d7e9e82d))
* **site:** describe the wrong-secret result of the setup check ([612d90f](https://github.com/Caputchin/terraform-provider-caputchin/commit/612d90ff23ee632f52237936bf94cf4dcf0c9a58))

## [1.4.0](https://github.com/Caputchin/terraform-provider-caputchin/compare/v1.3.0...v1.4.0) (2026-12-02)


### Features

* **whitelabel:** add caputchin_white_label_asset and caputchin_game_customization ([61602b9](https://github.com/Caputchin/terraform-provider-caputchin/commit/61602b95e69e8d912a0f7154c120c2f25f1c565b))
* **whitelabel:** add caputchin_white_label_asset and caputchin_game_customization ([146cd14](https://github.com/Caputchin/terraform-provider-caputchin/commit/146cd14d047d671e93aa532307c3ba48da68a12e))

## [1.3.0](https://github.com/Caputchin/terraform-provider-caputchin/compare/v1.2.0...v1.3.0) (2026-12-02)


### Features

* data sources for the proxy dashboards, HV summary, session games and setup check ([2ca1f9e](https://github.com/Caputchin/terraform-provider-caputchin/commit/2ca1f9e9cc59e41a7efbde5520e667ffbe10751f))
* **site:** add caputchin_site_proxy_dashboard and caputchin_troop_proxy_dashboard data sources ([97d5c90](https://github.com/Caputchin/terraform-provider-caputchin/commit/97d5c9086cd49a8a0f9c2a7152e33e473bb19e96))
* **site:** add caputchin_site_session_games data source ([e35245a](https://github.com/Caputchin/terraform-provider-caputchin/commit/e35245a7ee4578db4ce811604a742fcabd145877))
* **site:** add caputchin_site_setup_check data source ([58baddc](https://github.com/Caputchin/terraform-provider-caputchin/commit/58baddce1222864b66dfe0302adb5e361ae14e45))
* **troop:** add caputchin_troop_hosted_verification_summary data source ([2e30918](https://github.com/Caputchin/terraform-provider-caputchin/commit/2e30918af3db1fc98cfa22a73b5396b90134eb40))


### Bug Fixes

* **site:** read the lookup argument by path in caputchin_site_key and caputchin_site_stats ([2ef2724](https://github.com/Caputchin/terraform-provider-caputchin/commit/2ef272414b0cb4abd05ceab2160a7b4111d05cde))

## [1.2.0](https://github.com/Caputchin/terraform-provider-caputchin/compare/v1.1.0...v1.2.0) (2026-12-02)


### Features

* add preview_mode and reuse attributes to security-settings resources ([0f6adc3](https://github.com/Caputchin/terraform-provider-caputchin/commit/0f6adc309db77f6ae0b7528a889fdf9c9edef925))
* add the proxy interstitial fields to site_security_settings ([baf85a1](https://github.com/Caputchin/terraform-provider-caputchin/commit/baf85a177dae8e45048d37b773edce14c8c5018b))
* reuse troop-default override model on security_settings resources ([4bb2283](https://github.com/Caputchin/terraform-provider-caputchin/commit/4bb228341a7937560de84b5c75ac6ed06e1b7b92))
* **seats:** add caputchin_seat_occupants data source ([899f7bb](https://github.com/Caputchin/terraform-provider-caputchin/commit/899f7bb7e330d93775be253895adae33c4c888c0))
* **seats:** add caputchin_seat_occupants data source ([c47eeec](https://github.com/Caputchin/terraform-provider-caputchin/commit/c47eeeccc917a01a19f56bdc100a87cb72788088))
* **site:** add Proxy page-gate fields to security_settings (proxy_gate, proxy_ttl_seconds, proxy_fail_mode) ([0bd106d](https://github.com/Caputchin/terraform-provider-caputchin/commit/0bd106d70616f3d7d5c3dd196cbea8bd117770dd))
* **site:** expose instrumentation toggle on caputchin_site_config (ADR-0078) ([43cf6b2](https://github.com/Caputchin/terraform-provider-caputchin/commit/43cf6b216a4f5bbfd1838d53ee16ded92bd6c49e))

## [1.1.0](https://github.com/Caputchin/terraform-provider-caputchin/compare/v1.0.1...v1.1.0) (2026-06-01)


### Features

* **provider:** auto_update + computed pinned_version/update_available on caputchin_customized_game ([9e1515b](https://github.com/Caputchin/terraform-provider-caputchin/commit/9e1515b1343617a675dd36efbb48ca7bdd274ce4))
* **provider:** caputchin_custom_game_run_artifact resource (P13 slice 5) ([8702fc5](https://github.com/Caputchin/terraform-provider-caputchin/commit/8702fc582242a5afa1973be0de390a82715d83e1))
* **provider:** caputchin_site_security_settings + caputchin_troop_security_settings resources (Phase 11) ([d63cba3](https://github.com/Caputchin/terraform-provider-caputchin/commit/d63cba3518646dda306018eb10a04967f0b51cea))
* **provider:** surface register 409 with import hint + clarify re-pin is an imperative action ([c8be6d1](https://github.com/Caputchin/terraform-provider-caputchin/commit/c8be6d164a5c2684cff7f569268c9b4e3f9fd109))

## [1.0.1](https://github.com/Caputchin/terraform-provider-caputchin/compare/v1.0.0...v1.0.1) (2026-05-25)


### Bug Fixes

* **ci:** build single arm v6 variant to avoid goreleaser archive name collision ([9db2e69](https://github.com/Caputchin/terraform-provider-caputchin/commit/9db2e6983cb55df72fec6d6248d3da872ee7dac9))

## 1.0.0 (2026-05-25)


### ⚠ BREAKING CHANGES

* **site:** support in-place rotation via secret_version and replacement via rotation_triggers
* rename caputchin_team to caputchin_troop, team_id to troop_id

### Features

* **account:** add caputchin_account_token resource ([849f54c](https://github.com/Caputchin/terraform-provider-caputchin/commit/849f54cd695d6f637da40458363feb437b5912ee))
* **account:** caputchin_account data source + caputchin_site_stats ([492e28a](https://github.com/Caputchin/terraform-provider-caputchin/commit/492e28a3140f8640c4f2781cb14028456cbc278a))
* **provider:** http client + provider config + pat auth wiring ([62829c5](https://github.com/Caputchin/terraform-provider-caputchin/commit/62829c57d61dc0c23ddce4afc46f9406e8a08c6b))
* **provider:** white-label + game-customization override resources (ADR-0061) ([eb91923](https://github.com/Caputchin/terraform-provider-caputchin/commit/eb91923283cfabadfc463cceae3ce7b3a3d97198))
* rename caputchin_team to caputchin_troop, team_id to troop_id ([b065f96](https://github.com/Caputchin/terraform-provider-caputchin/commit/b065f96277c7757527b215658f5c7072d63eb065))
* **site:** add caputchin_hosted_verification resource and list data sources ([323e74f](https://github.com/Caputchin/terraform-provider-caputchin/commit/323e74f362ff04e6928cb7cdf8c6984f562e74ab))
* **site:** caputchin_site_config singleton with nullable patch semantics ([da8c99b](https://github.com/Caputchin/terraform-provider-caputchin/commit/da8c99be705ab7b60fc65cc90b43afa3f3ce2cd1))
* **site:** caputchin_site_key resource + data source with sensitive secret ([f26cc3f](https://github.com/Caputchin/terraform-provider-caputchin/commit/f26cc3f7412059b7cbf95830b8376eb5902a7f8e))
* **site:** support in-place rotation via secret_version and replacement via rotation_triggers ([7be2e87](https://github.com/Caputchin/terraform-provider-caputchin/commit/7be2e877c6d3a0e654a7d92dc26edf35297070df))
* **team:** caputchin_team resource + data source ([09bb08c](https://github.com/Caputchin/terraform-provider-caputchin/commit/09bb08c8fe8d060922c03fea61532421b6516450))
* **token:** in-place rotation via secret_version on caputchin_account_token (ADR-0056) ([4780c43](https://github.com/Caputchin/terraform-provider-caputchin/commit/4780c43f83925c3f277c6973892c85db96332111))
* **troop:** add caputchin_troop_pat and caputchin_troop_member resources ([0e91679](https://github.com/Caputchin/terraform-provider-caputchin/commit/0e91679d1bf14cb29e1f69d1b2709d5e11d89078))
* **troop:** expose can_manage on troop data sources and resource ([b6e48d5](https://github.com/Caputchin/terraform-provider-caputchin/commit/b6e48d50209c09625650afc412f7801813d9a876))
* **troop:** surface owner_email on the troop resource + data sources ([3e93ccf](https://github.com/Caputchin/terraform-provider-caputchin/commit/3e93ccf86209b5c46ce12d17e6fea659e0532136))


### Bug Fixes

* **docs:** correct MPL trademark non-grant section to §2.3 (was §1.10 + §3.4) ([3374e66](https://github.com/Caputchin/terraform-provider-caputchin/commit/3374e6615642c254aa356af878ee256db52b155c))
* **provider:** add computed id to override resources for import + state tracking ([cc3fc10](https://github.com/Caputchin/terraform-provider-caputchin/commit/cc3fc109574203485c54187ffc172b3b049be8e7))
* **provider:** default endpoint to apex caputchin.com/api (api subdomain not live) ([ff624f4](https://github.com/Caputchin/terraform-provider-caputchin/commit/ff624f47c5bf96bfdcaa141e9ee791db5334584c))
* **provider:** drift-proof preset values; game-axis overrides now require a registered game ([830a6bd](https://github.com/Caputchin/terraform-provider-caputchin/commit/830a6bd28fa0726787b2d7f035badc8347998f8c))

## Changelog

All notable changes to this provider are recorded here. This file is
maintained automatically by release-please from Conventional Commit messages;
do not edit it by hand.
