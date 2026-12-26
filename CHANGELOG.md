<a name="unreleased"></a>
## [0.14.0](https://github.com/onasunnymorning/domain-os/compare/v0.13.0...v0.14.0) (2026-12-26)


### Features

* a registrar's family is visible on the registrar, and families move under Registrars ([0447669](https://github.com/onasunnymorning/domain-os/commit/044766919875f1a3db6dcff344ed4a1de88f87a6))
* a registrar's family is visible where the registrar is ([dab5fb8](https://github.com/onasunnymorning/domain-os/commit/dab5fb8d5e50173bb515529f1dc2f47d1462f06c))
* a report of domains by registrar family ([ae63d47](https://github.com/onasunnymorning/domain-os/commit/ae63d4733f1b00d123f485630367e0273c4914d4))
* a shipped catalogue of registrar groups, offered as suggestions an administrator accepts ([23d0a0d](https://github.com/onasunnymorning/domain-os/commit/23d0a0db6187fe6bf0f0cd8994892e0a53d178e9))
* a signed mark file is read and its signature checked (9c, part 1) ([ade6396](https://github.com/onasunnymorning/domain-os/commit/ade639697d91cd4b51273ac3c2fcd2ef05f9f48c))
* a signed mark file is read and its signature checked (9c) ([6882ba2](https://github.com/onasunnymorning/domain-os/commit/6882ba2ac8689f4d668b41952478cc2af7a31e9b))
* a sunrise registration is made over EPP on a verified signed mark (9c, part 2) ([f5db98b](https://github.com/onasunnymorning/domain-os/commit/f5db98bf32edc0e0e9bea757dd58658f8e4e170d))
* a sunrise registration is made over EPP on a verified signed mark (9c) ([84f3b30](https://github.com/onasunnymorning/domain-os/commit/84f3b30c2c280d20e81ea8b4480fc4de267e0deb))
* **api:** launch a registry report backfill for TLDs and a month range ([75683c1](https://github.com/onasunnymorning/domain-os/commit/75683c17b43d13855100e0035bf85f0fae752707))
* **domains:** list held registrars' expiring domains by default; the expiry loop excludes them ([0fc179c](https://github.com/onasunnymorning/domain-os/commit/0fc179c9f67490e7a3cf99ecaef665621b31e589))
* **epp:** launch applications over EPP (ADR 0024 §3, roadmap 8c) ([6d0548d](https://github.com/onasunnymorning/domain-os/commit/6d0548dc64be022cfc20afd6d8b4d8f20821a216))
* **epp:** launch applications over EPP (ADR 0024 §3, roadmap 8c) ([a4b8f13](https://github.com/onasunnymorning/domain-os/commit/a4b8f13ab5f7cddd0bd50822120105b285c98201))
* **epp:** launch-1.0 for first-come launch phases (ADR 0024 §2, launch series PR 2) ([636bd12](https://github.com/onasunnymorning/domain-os/commit/636bd12b59cce0aa2f0eaf68f6b851b443e57336))
* **epp:** the launch-1.0 extension for first-come launch phases (ADR 0024 §2, roadmap 8b) ([d2a4d5c](https://github.com/onasunnymorning/domain-os/commit/d2a4d5cea0604f4546c3d992a7d54d594bedb985))
* **escrow-import:** QA lists the host names the import will refuse ([8cc5c04](https://github.com/onasunnymorning/domain-os/commit/8cc5c04e8ca103321e5485694f4e2d7d48495384))
* **escrow-import:** repair host names with an invisible character, and list the names the import refuses ([290c70e](https://github.com/onasunnymorning/domain-os/commit/290c70eaf98a786cebda7393f300205c424df848))
* **escrow-import:** stage a host name without its invisible character ([d966227](https://github.com/onasunnymorning/domain-os/commit/d9662271f9e406d9f0a851e5be45977dd1d32674))
* **escrow:** import hosts per registrar, as ADR 0006 has them ([59eabd4](https://github.com/onasunnymorning/domain-os/commit/59eabd4d8eeca4e996d0e36351fe2f2dba6b6ff7))
* **escrow:** import only hosts in use, one per registrar; ADR 0006: one host model ([61d16c4](https://github.com/onasunnymorning/domain-os/commit/61d16c4f07849c22855b2056f754bdb15a95c361))
* **escrow:** import the deposit's pending transfers ([b7ab08f](https://github.com/onasunnymorning/domain-os/commit/b7ab08fc13ce549c37893474c47f208e22938de7))
* **escrow:** import the deposit's pending transfers ([f438b4f](https://github.com/onasunnymorning/domain-os/commit/f438b4f8aaa22a62d93302e96d3beda84f35e4cd))
* **escrow:** one host model on import; amend ADR 0006 ([ff450fd](https://github.com/onasunnymorning/domain-os/commit/ff450fd1f0975cf931160e5931da4220082b04a3))
* **escrow:** provision unmapped sponsors from the directory; acknowledge registrars that are not ready ([f7d4f27](https://github.com/onasunnymorning/domain-os/commit/f7d4f27a8fd787132de9be616bb710c6e5d993d9))
* **escrow:** provision unmapped sponsors from the directory; acknowledge registrars that are not ready ([df3649c](https://github.com/onasunnymorning/domain-os/commit/df3649cc97b5325a6b474b01c116954e7dc76213))
* **escrow:** stage only hosts in use, no addresses on copies, glue flags on import ([831aae0](https://github.com/onasunnymorning/domain-os/commit/831aae0f5b447197b329fcfc300876cd5e409d28))
* **escrow:** stage the deposit's transfers and fail the gate on pendingTransfer domains ([7917aed](https://github.com/onasunnymorning/domain-os/commit/7917aed17c0dd60c5096dab233eb17b454ced500))
* **escrow:** stage the deposit's transfers and fail the gate on pendingTransfer domains ([dd70732](https://github.com/onasunnymorning/domain-os/commit/dd70732f1571aa48fe4a9f166a4114411d34808f))
* **escrow:** verify hosts, links and addresses after import ([1fa9284](https://github.com/onasunnymorning/domain-os/commit/1fa9284542166f4d8f00fe19651291e8e03b2315))
* **explore:** addresses, wording and query hooks for the public pages ([e7bb15a](https://github.com/onasunnymorning/domain-os/commit/e7bb15a8230781459e7a302ae1068e869c6913fd))
* **explore:** domain rules for search, organisation slugs and comparable months ([74ff983](https://github.com/onasunnymorning/domain-os/commit/74ff9834080787e432aa08af246d9f5dfe3e238d))
* **explore:** public HTTP routes under /public/v1/explore ([ba97563](https://github.com/onasunnymorning/domain-os/commit/ba975637fba07813a4d040068b57d9ccfa5ff336))
* **explore:** public search, application and comparison pages ([2cb82a5](https://github.com/onasunnymorning/domain-os/commit/2cb82a5f072ad2b0b69ce0db229b35de3cb0c7ef))
* **explore:** public UI for search, application and comparison (T8) ([337adc3](https://github.com/onasunnymorning/domain-os/commit/337adc3faa94697d7e0cc88a5087a6e4e193627d))
* **explore:** the public read service (ADR 0029, T7) ([5c8d296](https://github.com/onasunnymorning/domain-os/commit/5c8d29635203abec4f72efa475322e8e71bdcb50))
* **explore:** the read service and its Postgres reads ([b6fcda5](https://github.com/onasunnymorning/domain-os/commit/b6fcda523799b2648fd4cf006b31f1cf06c89301))
* **explore:** the read-only binary, its image and local dev wiring ([357a970](https://github.com/onasunnymorning/domain-os/commit/357a970f3fba9a9e14bc972b6e18c3f08db644ea))
* **explore:** typed client for the six public Explore routes ([1db53a2](https://github.com/onasunnymorning/domain-os/commit/1db53a2f847b73e65b4d5b30f2845958793bbf39))
* **frontend:** a borderless shell with workspaces and a collapsible rail ([c78714c](https://github.com/onasunnymorning/domain-os/commit/c78714ca265e2dc8fb3b93d6ea5c5299af27ac8e))
* **frontend:** a borderless shell with workspaces and a collapsible rail ([1b17cb9](https://github.com/onasunnymorning/domain-os/commit/1b17cb93f5091a25e948d20621d97c0012852c86))
* **frontend:** backfill form for refresh-registry-reports in the Launchpad ([e27c5a3](https://github.com/onasunnymorning/domain-os/commit/e27c5a3e4ce0c723435aada61b234c2754a5ad5c))
* **frontend:** domains, TLDs and registry operators lists in the registrars layout ([636fd2d](https://github.com/onasunnymorning/domain-os/commit/636fd2d8db72da21626fd47398b8fc57f2a474d2))
* **frontend:** draw the domains, TLDs and registry operators lists like the registrars one ([e3704c9](https://github.com/onasunnymorning/domain-os/commit/e3704c979207979787ee13856ae13b32b2444d86))
* **frontend:** draw the other registrar lists like the system one ([794254a](https://github.com/onasunnymorning/domain-os/commit/794254a5fe45e7ae7af9708530d505cac42f0ffd))
* **frontend:** draw the other registrar lists like the system one ([4c25efd](https://github.com/onasunnymorning/domain-os/commit/4c25efd2ecabcfdb844fcb13030778cbec142826))
* **frontend:** editorial components, view state in the address, and pinned views ([9f20cb7](https://github.com/onasunnymorning/domain-os/commit/9f20cb700a4f0bf4d1ada68fed4989168d1f791d))
* **frontend:** editorial components, view state in the address, and pinned views ([83f106c](https://github.com/onasunnymorning/domain-os/commit/83f106c05b5f24aba534f4530ee27a943b662fba))
* **frontend:** glass tabs, a glass filter bar and a pinned header on Registrars ([ca53707](https://github.com/onasunnymorning/domain-os/commit/ca53707a338c5e2b6d0de359f7c14355e23c9fef))
* **frontend:** glass tabs, a glass filter bar and a pinned header on Registrars ([a138db8](https://github.com/onasunnymorning/domain-os/commit/a138db82ab174e44dc2b561c601c5de60bfc61e5))
* **frontend:** launch settings and applications in the admin UI (ADR 0024, roadmap 8e) ([c695690](https://github.com/onasunnymorning/domain-os/commit/c6956903f10d31054796c57928db6ce4f77489f7))
* **frontend:** launch settings and applications in the admin UI (ADR 0024, roadmap 8e) ([0500614](https://github.com/onasunnymorning/domain-os/commit/0500614415e515d340d1824ef0ac9db751c7aa4d))
* **frontend:** make the Workflow Launchpad a searchable list ([2bce52c](https://github.com/onasunnymorning/domain-os/commit/2bce52c7140db1876b3192062f39337412326711))
* **frontend:** make the Workflow Launchpad a searchable list ([b0e9204](https://github.com/onasunnymorning/domain-os/commit/b0e9204274af3237ddaba4072565f494297477b7))
* **frontend:** platform settings page with the rules for registrars that are not connected ([0af51cf](https://github.com/onasunnymorning/domain-os/commit/0af51cf4dffcf77417189d6ad870b8cc2ba0d85e))
* **frontend:** platform settings page with the rules for registrars that are not connected ([19b57ab](https://github.com/onasunnymorning/domain-os/commit/19b57aba4cceae796c6b787c10faee74610c8b8f))
* **frontend:** put a page's tabs on its title line ([eed5db3](https://github.com/onasunnymorning/domain-os/commit/eed5db3a84d77d4221830f618c13fb0d42004f85))
* **frontend:** put a page's tabs on its title line ([3c72f36](https://github.com/onasunnymorning/domain-os/commit/3c72f360003a7e85ef9d759d0302298a4fe03abb))
* **frontend:** suggest an operator's website and phone from IANA's record ([1c44564](https://github.com/onasunnymorning/domain-os/commit/1c44564df85fa063e243c398cbf28ad269b341dc))
* **frontend:** suggest an operator's website and phone from IANA's record ([23d6796](https://github.com/onasunnymorning/domain-os/commit/23d6796478c5df3fec90aa103cabf12e07d51efd))
* **frontend:** the Launchpad asks what refresh-registry-reports should fetch ([47d575e](https://github.com/onasunnymorning/domain-os/commit/47d575eb4d00e3dd70e17095df4a169e7452570e))
* **frontend:** the Portfolio Overview, the operator's first view ([a0b2c48](https://github.com/onasunnymorning/domain-os/commit/a0b2c482e1e2e966e07757836c56bde17e55639d))
* **frontend:** the Portfolio Overview, the operator's first view ([f862c9d](https://github.com/onasunnymorning/domain-os/commit/f862c9dfe8265e5be2bbfaccacdd56a3c1e57292))
* **frontend:** the Registrars directory, and what the two directories share ([91da976](https://github.com/onasunnymorning/domain-os/commit/91da9761aa54fae0b8569dbb9d3162b980712387))
* **frontend:** the Registrars directory, and what the two directories share ([6ede319](https://github.com/onasunnymorning/domain-os/commit/6ede31902918603f128dea7ec73a4faa07ef33a4))
* **frontend:** the Registrars page, borderless, with "/" to search ([c6b4aed](https://github.com/onasunnymorning/domain-os/commit/c6b4aedf7712205e53890e8a66d891f1d11ae28a))
* **frontend:** the Registrars page, borderless, with "/" to search ([54614d8](https://github.com/onasunnymorning/domain-os/commit/54614d8a4fb9e2e05be24b90835df7b6f2c58255))
* **frontend:** the TLDs directory, every TLD side by side ([3bee39f](https://github.com/onasunnymorning/domain-os/commit/3bee39f85c83d1184e587cdc56548dc0974b57ef))
* **frontend:** the TLDs directory, every TLD side by side ([0009d57](https://github.com/onasunnymorning/domain-os/commit/0009d578edb30664e1782f79b5fdfe9f6d70cc00))
* **frontend:** the Tranquil Cockpit palette, fonts and sky backdrop ([12b8b8a](https://github.com/onasunnymorning/domain-os/commit/12b8b8a2214fe8835ef0f6f42f9940f2f6487996))
* **frontend:** the Tranquil Cockpit palette, fonts and sky backdrop ([b03fe85](https://github.com/onasunnymorning/domain-os/commit/b03fe8507cc47e5d3a2dfcf721e468892fc16505))
* **hosts:** transfer and EPP host update follow the one host model ([646a467](https://github.com/onasunnymorning/domain-os/commit/646a4671743399488f48307755dc671f46d01c02))
* **hosts:** transfer and EPP host update follow the one host model ([ade8206](https://github.com/onasunnymorning/domain-os/commit/ade8206c7e0208b11e0576e2618eebcf3c14c85e))
* ICANN's test signed marks verify, and the signature's key info reference is checked ([ee4d7b7](https://github.com/onasunnymorning/domain-os/commit/ee4d7b7c72505aade78df08ce2a7be812acb1604))
* **launch:** allocation of applications through the admin API (ADR 0024 §3, roadmap 8d) ([69ae8c0](https://github.com/onasunnymorning/domain-os/commit/69ae8c08fca20a2a665faefd2bb22648325efc91))
* **launch:** allocation of applications through the admin API (ADR 0024 §3, roadmap 8d) ([62d8934](https://github.com/onasunnymorning/domain-os/commit/62d8934c3daaae3c704721ee285acaf159890fb0))
* **lifecycle:** named lifecycle policies replace the phase's inline timing (ADR 0023) ([c8fe586](https://github.com/onasunnymorning/domain-os/commit/c8fe586ad84daef32846b09ad62a601efc87366c))
* **lifecycle:** named lifecycle policies replace the phase's inline timing (ADR 0023) ([dbc6707](https://github.com/onasunnymorning/domain-os/commit/dbc67073a31059c80905cbf5bbbf0169a18d9780))
* list exports, direct under a cutoff and through the worker above it (ADR 0031) ([af7ad11](https://github.com/onasunnymorning/domain-os/commit/af7ad11f950270c4759ec30f9167ae88a606225f))
* list exports, direct under a cutoff and through the worker above it (ADR 0031) ([f8c57e3](https://github.com/onasunnymorning/domain-os/commit/f8c57e33a2bbeabb6bc1ca055904d94562bf648e))
* **phases:** launch settings and one phase-resolution rule (ADR 0024, launch series PR 1) ([8bf5fa1](https://github.com/onasunnymorning/domain-os/commit/8bf5fa161f0c850f3e2599a84ac406fe09e7f718))
* **phases:** launch settings, one phase-resolution rule, registration phase (ADR 0024, PR 1 of the launch series) ([69497b0](https://github.com/onasunnymorning/domain-os/commit/69497b072cead2d3387d7f04c0d1ecc75a0675e3))
* **phases:** one phase governs an existing domain; a phase may lock its renewal price ([1c54960](https://github.com/onasunnymorning/domain-os/commit/1c54960ea0b4d983c835f185938680212ffbc210))
* **phases:** one phase governs an existing domain; a phase may lock its renewal price ([9df5bc5](https://github.com/onasunnymorning/domain-os/commit/9df5bc5ace71857f5b6f7e6a479d38ff37424d76))
* portfolio analytics, registrations, deletions and net adds over a period ([50c4b33](https://github.com/onasunnymorning/domain-os/commit/50c4b3378ea65dab44f11f9e9f3048dbf2d80384))
* portfolio analytics, registrations, deletions and net adds over a period ([1dfe0f3](https://github.com/onasunnymorning/domain-os/commit/1dfe0f349ead89b7393c352d96b41c9c7041469e))
* **pricing:** a phase's fees are charged on the registration only ([dcf1727](https://github.com/onasunnymorning/domain-os/commit/dcf17279ca9c9cceb47cd807b09e858156785332))
* **reference:** a registry report file version, its states and its port ([f58f022](https://github.com/onasunnymorning/domain-os/commit/f58f022fe9149107e55e485c928ff60e1202cb49))
* **reference:** add the monthly registry report to the domain ([0c4bee5](https://github.com/onasunnymorning/domain-os/commit/0c4bee5ca1ec3f0661eff5ae9b5f12a041831838))
* **reference:** add the peer link entity ([8334f7b](https://github.com/onasunnymorning/domain-os/commit/8334f7b5a66ebfa6b93aa40292c8487ea98eb5ef))
* **reference:** administrators see the registry reports that are stored ([6413a89](https://github.com/onasunnymorning/domain-os/commit/6413a89843e7ffb73ffc9e7a34e15f5f3fe8c4fd))
* **reference:** administrators see the registry reports that are stored ([e6252d3](https://github.com/onasunnymorning/domain-os/commit/e6252d35dd8fa2bc9054bdd82774eb099742424d))
* **reference:** administrators see the registry reports that are stored ([3d1df24](https://github.com/onasunnymorning/domain-os/commit/3d1df248bd87159b16c344cec980d8415ed6743e))
* **reference:** answer 409 to an applications upload older than the stored one ([8fb61f1](https://github.com/onasunnymorning/domain-os/commit/8fb61f1d3effa1386ebbefdb20987fc37d6d3043))
* **reference:** application observations and registrar name history (Explore T5) ([8cad884](https://github.com/onasunnymorning/domain-os/commit/8cad884d66822445364a06ec51fed0a212dbb834))
* **reference:** ask for the TLD name first and propose its operator ([6d218fa](https://github.com/onasunnymorning/domain-os/commit/6d218fa0dc3839ea8f8194da483c50b484bc8c5d))
* **reference:** ask for the TLD name first and propose its operator ([b39862f](https://github.com/onasunnymorning/domain-os/commit/b39862f175c348dd71696bdb0add77b2cc041c5a))
* **reference:** calculate Explore's registrar comparison in one function ([f1ec9a1](https://github.com/onasunnymorning/domain-os/commit/f1ec9a102b642b5d28853b453c27beb26645a765))
* **reference:** ecosystem reference data, starting with ICANN gtlds.json ([8ff2a02](https://github.com/onasunnymorning/domain-os/commit/8ff2a0288cce7b350af99202c423342934345f3f))
* **reference:** ecosystem reference data, starting with ICANN gtlds.json ([58790bd](https://github.com/onasunnymorning/domain-os/commit/58790bdaf8c3313e60ea2a5bcfdf48673b041096))
* **reference:** Explore's first slice: ADR 0029, registry report parser, comparison ([adf11c0](https://github.com/onasunnymorning/domain-os/commit/adf11c036dc2f22308a1ce729132f464bda77fcc))
* **reference:** fetch ICANN's monthly registry reports (Explore T4) ([10acc18](https://github.com/onasunnymorning/domain-os/commit/10acc18c1b89c545557f248e1d0a8a296a671d6d))
* **reference:** fetch ICANN's monthly registry reports, ten seconds apart ([8ade068](https://github.com/onasunnymorning/domain-os/commit/8ade0689782961f86a1618c80126331a7716d4ac))
* **reference:** fetch ICANN's registry functions activity report too ([a62c24f](https://github.com/onasunnymorning/domain-os/commit/a62c24f6ee2013ce46d17a383bfd322273cfb010))
* **reference:** fetch ICANN's registry functions activity report too ([20c6d1c](https://github.com/onasunnymorning/domain-os/commit/20c6d1cab7e1ce09613517fabf2a2213c5adca7b))
* **reference:** history of applications and registrar names as periods ([f86098c](https://github.com/onasunnymorning/domain-os/commit/f86098cd81495062ad359193b8386f5dc6296788))
* **reference:** IANA root data as the second reference source, and a TLD type the caller can choose ([172d692](https://github.com/onasunnymorning/domain-os/commit/172d692f0578304511f08b5af7281c01d520a63a))
* **reference:** IANA's root data as the second reference source, and a TLD type the caller can choose ([c143be6](https://github.com/onasunnymorning/domain-os/commit/c143be6adba44e4859dcfcf5e414fc073e3db73a))
* **reference:** ICANN's list of accredited registrars as a reference source ([b89f165](https://github.com/onasunnymorning/domain-os/commit/b89f165a6d866415bce57ee4161de747d637710c))
* **reference:** ICANN's list of accredited registrars as a reference source ([1258b65](https://github.com/onasunnymorning/domain-os/commit/1258b65b81b7ba1da5a907282d29f9939379dc3d))
* **reference:** keep application observations and registrar names in Postgres ([0c966b5](https://github.com/onasunnymorning/domain-os/commit/0c966b50ae8ab4f0237d4651045643911d4518b1))
* **reference:** look one registrar up over RDAP and WHOIS, on the worker ([e9e1f21](https://github.com/onasunnymorning/domain-os/commit/e9e1f2169aabeee34ad3a0522b474f84a0db9ff9))
* **reference:** look one registrar up over RDAP and WHOIS, on the worker ([5bb8126](https://github.com/onasunnymorning/domain-os/commit/5bb81260b42f989ada7090fc1760151b62aa875c))
* **reference:** parse ICANN's per-registrar transactions report ([cfde16b](https://github.com/onasunnymorning/domain-os/commit/cfde16b40406d0ac767aca411b324b6180521c71))
* **reference:** peer links for Explore (T6) ([d291ca3](https://github.com/onasunnymorning/domain-os/commit/d291ca37337dc9b21c2c9293eaddfac392f61f5b))
* **reference:** reference data in the setup wizards and on the TLD page ([7fabbb6](https://github.com/onasunnymorning/domain-os/commit/7fabbb6b5379a56edec92b8b5f1056c465480307))
* **reference:** routes that serve a registrar's suggestion and ask for its lookup ([08d9ab1](https://github.com/onasunnymorning/domain-os/commit/08d9ab1a5684373863fd1d9a96821aa30049cd6d))
* **reference:** say which registry reports a run asks for ([bfe58b5](https://github.com/onasunnymorning/domain-os/commit/bfe58b572fefe6f5622aa68ec2fa33ef6759229c))
* **reference:** show IANA's root data in the UI and let the wizard choose the TLD type ([0b51144](https://github.com/onasunnymorning/domain-os/commit/0b51144961efd67f144673ba75d858646c75230d))
* **reference:** show what ICANN publishes in the setup wizards and on the TLD page ([708ab73](https://github.com/onasunnymorning/domain-os/commit/708ab733c2e11b080e4e27c2c21511285fb909d3))
* **reference:** store peer links in reference_peer_links ([435f738](https://github.com/onasunnymorning/domain-os/commit/435f73895bac1ec03aeb3b58fe49a5cf575a2cfa))
* **reference:** store registry reports as versioned files in Postgres ([5e96e0f](https://github.com/onasunnymorning/domain-os/commit/5e96e0fbbf1e4663054d7ce365af2afa5a447bd4))
* **reference:** the 2026 round gTLD applications, uploaded by an administrator ([4ed4c87](https://github.com/onasunnymorning/domain-os/commit/4ed4c87b2c59b18241ad198aaa16f5bb6a10d1c2))
* **reference:** the 2026 round gTLD applications, uploaded by an administrator ([1352a4c](https://github.com/onasunnymorning/domain-os/commit/1352a4cc1d970cbfd10b0126110415a37d66556f))
* **reference:** the Public Suffix List as a reference source ([1fe4893](https://github.com/onasunnymorning/domain-os/commit/1fe4893dba5996b26f31e5f1a92b5e8c0e4e834f))
* **reference:** the Public Suffix List as a reference source ([6dffac3](https://github.com/onasunnymorning/domain-os/commit/6dffac3347aca27a43a1cdd0f620e04e0cefa8e2))
* **reference:** the registrar directory and Spec 5 labels as reference sources ([50be41f](https://github.com/onasunnymorning/domain-os/commit/50be41f34633ce17617ee8817deb5a2e8beb0ed7))
* **reference:** track the registrar directory and Spec 5 labels as reference sources ([b2b929a](https://github.com/onasunnymorning/domain-os/commit/b2b929ae95e4c75ada84ee1abd7050e62aa426e1))
* **reference:** upload and list reviewed peer links on the admin API ([e38182f](https://github.com/onasunnymorning/domain-os/commit/e38182f1d9b29069bb2e28d4dc259c361cac709e))
* **reference:** versioned storage for ICANN's monthly registry reports (Explore T3) ([84cb740](https://github.com/onasunnymorning/domain-os/commit/84cb74072f7ed6798821cc11c4beff33e00fe871))
* **reference:** what to suggest for each field when a registrar is onboarded ([2857e6a](https://github.com/onasunnymorning/domain-os/commit/2857e6a970281e704d7fbe5e815d6685569e82c2))
* registrar families become a registrar concept, limited on EPP only by choice ([9d5866d](https://github.com/onasunnymorning/domain-os/commit/9d5866d99d7b9c1184227a9fc6be46e5c54fe2d8))
* registrar families become a registrar concept, limited on EPP only by choice ([ec57b88](https://github.com/onasunnymorning/domain-os/commit/ec57b88b047e26174ff3b7c33165f53a116955b8))
* **registrar:** a connection state, and no EPP login until a registrar is connected ([47aa9b3](https://github.com/onasunnymorning/domain-os/commit/47aa9b3be9c1d221f78b5051807638d04c100035))
* **registrar:** a connection state, and no EPP login until a registrar is connected ([1665d91](https://github.com/onasunnymorning/domain-os/commit/1665d912d289c28cbf7fe0014fca37b15284eb03))
* **registrar:** provision a registrar from the IANA directory, and onboard it ([9e906a5](https://github.com/onasunnymorning/domain-os/commit/9e906a57b3e85d1c65a41fd166e1b315f5bd166c))
* **registrar:** provision a registrar from the IANA directory, and onboard it ([330a4f6](https://github.com/onasunnymorning/domain-os/commit/330a4f617c6f8e6c1cc0a7bf77cc669e87c0c707))
* **registrar:** reconcile registrars with the IANA directory; remove the bulk sync ([c90fb56](https://github.com/onasunnymorning/domain-os/commit/c90fb563f524fcb7c7b87f349fc925047571d8fb))
* **registrar:** reconcile registrars with the IANA directory; remove the bulk sync ([989ea75](https://github.com/onasunnymorning/domain-os/commit/989ea7544720c9fd965d15753f7ebc9536be45fd))
* **registrars:** bound auto-renewal and watch poll queues for registrars that are not connected ([94f78b9](https://github.com/onasunnymorning/domain-os/commit/94f78b991ac075d49076c4ae900cb8175a7f4a78))
* **registrars:** pre-fill the onboarding form from public sources ([68e7df0](https://github.com/onasunnymorning/domain-os/commit/68e7df08199f6ff031de73e68e89d507d3e7cbea))
* **registrars:** record where a terminated registrar's domains are to land ([252904a](https://github.com/onasunnymorning/domain-os/commit/252904a6838c02f5c31fe602d3736295a6690bb8))
* **registrars:** record where a terminated registrar's domains are to land ([5f98dbd](https://github.com/onasunnymorning/domain-os/commit/5f98dbd7503ff4a1298908413b90407b23bba7d4))
* **registrars:** rules for registrars that are not connected (ADR 0028, decision 5) ([0e03ba2](https://github.com/onasunnymorning/domain-os/commit/0e03ba24a7fe7dfc6af9b040cfb668ea5c2864d0))
* **registrars:** the onboarding form fills in what the sources suggest ([b42910a](https://github.com/onasunnymorning/domain-os/commit/b42910a212d83ea2f8f6bd4f4461aa8d3bb8e517))
* sunrise settles first on every registration and allocation (9c) ([6af0446](https://github.com/onasunnymorning/domain-os/commit/6af04466c8cc449329e038bd946ce81d4ea75a1c))
* sunrise settles first on every registration and allocation (9c) ([ac8cb92](https://github.com/onasunnymorning/domain-os/commit/ac8cb92bdaebd5eb69a0d4c26e2f5490f6b05c6c))
* the evidence half of the rights protection model (ADR 0026, roadmap 9b part 2) ([e3b40a0](https://github.com/onasunnymorning/domain-os/commit/e3b40a03b64399e4ebfd0bd65c06e19c33b61875))
* the evidence half of the rights protection model (ADR 0026, roadmap 9b part 2) ([7e92e53](https://github.com/onasunnymorning/domain-os/commit/7e92e53a3bcb53a5e3043c6144c09ec1a0f0885c))
* the launch plan and claims as coverage (ADR 0026, roadmap 9b part 1) ([12d5230](https://github.com/onasunnymorning/domain-os/commit/12d5230fdf36cdf137eb21c1f6b2852c2a1cbcee))
* the launch plan and claims as coverage (ADR 0026, roadmap 9b part 1) ([21b44b4](https://github.com/onasunnymorning/domain-os/commit/21b44b4b38713ff3dd820c0dd391672ccdad0792))
* the TMCH certificate revocation list is fetched, stored and refreshed ([5192774](https://github.com/onasunnymorning/domain-os/commit/5192774031d6fc2215417015e3a567ce78ef3e5e))
* the TMCH certificate revocation list is fetched, stored and refreshed (9b) ([ec407ba](https://github.com/onasunnymorning/domain-os/commit/ec407ba94ca565b21323fc523714e133bff998f4))
* **tmch:** TMCH data as platform-wide tables refreshed on a schedule (ADR 0024 §4.1, roadmap 9a) ([418bc97](https://github.com/onasunnymorning/domain-os/commit/418bc972035067832decef28bf2d3e02df0be604))
* **tmch:** TMCH data as platform-wide tables refreshed on a schedule (ADR 0024 §4.1, roadmap 9a) ([0ec9e94](https://github.com/onasunnymorning/domain-os/commit/0ec9e94a5d8ec74093e50d353db3e9e2d3823273))
* trademark records and released-name coverage are stored, and a registrar's TMCH test date is set (9b) ([45fc04e](https://github.com/onasunnymorning/domain-os/commit/45fc04e8eb05d3bc726bf221f3cb0c1da61724d5))
* trademark records and released-name coverage are stored; a registrar's TMCH test date is set (9b) ([2b00ddb](https://github.com/onasunnymorning/domain-os/commit/2b00ddb7e0881c73952254445f5d560b5cf05d31))
* **transfer:** copy contacts in mandatory roles to the gaining registrar ([d707513](https://github.com/onasunnymorning/domain-os/commit/d7075135b81da0af1c71048fd5585f647387753f))
* **transfer:** copy contacts in mandatory roles to the gaining registrar (ADR 0006) ([3ed3676](https://github.com/onasunnymorning/domain-os/commit/3ed3676f21f54bcfcba734ed9f6b4685d7fd0d0d))
* **worker:** refresh-registry-reports, the workflow that runs the fetcher ([62bb45f](https://github.com/onasunnymorning/domain-os/commit/62bb45f765d8c8c0616115315661285a0cdb25f5))


### Bug Fixes

* a CA rollover replaces the revocation list, one statement reads it, and its alerts need a feed ([1c30776](https://github.com/onasunnymorning/domain-os/commit/1c30776353c352748c91ae63a6df8b969f7634d0))
* a registrar profile update keeps the TMCH testing marker ([bf1a9f6](https://github.com/onasunnymorning/domain-os/commit/bf1a9f66bb010978fea2b28e0829c2da416a40aa))
* a released name's coverage shorter than the 90 days is not stored ([93a45d6](https://github.com/onasunnymorning/domain-os/commit/93a45d63ea34a9a6a7a8749fd64cc5dc4672df1a))
* a retry is compared with the family as last saved, not as loaded ([f175707](https://github.com/onasunnymorning/domain-os/commit/f175707cb2d23a764701cf699fe629242e6a4712))
* a signed mark is one bounded document, and its references and transforms are not repeated ([b921f69](https://github.com/onasunnymorning/domain-os/commit/b921f69cab5733200410dbee9d2b03b851e4170f))
* a signed mark's attributes are bounded, not repeated, and read without a namespace ([3f167ee](https://github.com/onasunnymorning/domain-os/commit/3f167eee26c8893826d80171d937cfcffe6426bc))
* a sunrise create refuses a stale SMD revocation list, and verifies the mark last ([1c60457](https://github.com/onasunnymorning/domain-os/commit/1c60457e8758ed74dfed75d3c678af94decd3f04))
* a trademark record refuses a zero registration or report time ([0d77ef8](https://github.com/onasunnymorning/domain-os/commit/0d77ef8263f0b8de1d6445c17716141d3bbb95fd))
* a trademark record's evidence is whole or absent, and its constructors validate ([c48fb2e](https://github.com/onasunnymorning/domain-os/commit/c48fb2e55a76680a03d9471a0ebfd65b6a351e18))
* an expired revocation list refuses, and a trademark record names its domain and report time ([225cba9](https://github.com/onasunnymorning/domain-os/commit/225cba96048e1f737d41d8ce74413b053d7fb075))
* **bootstrap:** delete retired Temporal schedules on worker startup ([e968e64](https://github.com/onasunnymorning/domain-os/commit/e968e64b16780426c144e14edf3641beb710aede))
* **bootstrap:** delete retired Temporal schedules on worker startup ([cfde71e](https://github.com/onasunnymorning/domain-os/commit/cfde71e2544a056aa7ce2f3923c1295174cb4440))
* **bootstrap:** pause a retired schedule first; terminate RestoreWorkflow runs ([ebf0606](https://github.com/onasunnymorning/domain-os/commit/ebf060668a8f21eb28321dc4476466ab861967dc))
* **contacts:** a postal info with a blank required field survives reads and updates ([1d38358](https://github.com/onasunnymorning/domain-os/commit/1d3835830b0c1d8b04ef7c2a1edf5a6461156894))
* **contacts:** keep a postal info with a blank required field on read and update ([b91cdba](https://github.com/onasunnymorning/domain-os/commit/b91cdbaab54108f52bc4e8f35d7a2f551f44d742))
* declare an export file's length so a broken download is not taken for a whole file ([ecb92cb](https://github.com/onasunnymorning/domain-os/commit/ecb92cbafc489d453194c608a7aa71d3d03b75e0))
* **deps:** bump grpc-gateway to v2.29.0 for CVE-2026-37236 ([de90851](https://github.com/onasunnymorning/domain-os/commit/de9085164d324ca437d3c18cc85407f797faa46c))
* **deps:** Go 1.26.11 and patched x/net, x/crypto, temporal api; let release-please read its config ([cecfa0b](https://github.com/onasunnymorning/domain-os/commit/cecfa0baf5ad96039c1aa4463aad647fac6d7c78))
* **deps:** Go 1.26.11, patched modules, alpine 3.24; let release-please read its config ([d4e82bf](https://github.com/onasunnymorning/domain-os/commit/d4e82bffabc4ebf5bf6562d0c56a2ca71eb9e6f2))
* **dev:** run local MinIO on images that can still be pulled ([802ed92](https://github.com/onasunnymorning/domain-os/commit/802ed925dee887db77964dd9c377f45415b6f617))
* **dev:** run local MinIO on images that can still be pulled ([f228537](https://github.com/onasunnymorning/domain-os/commit/f228537db8fa323b1bd3080711c278c059d24259))
* **dns:** glue only for the host its domain's sponsor holds ([f6d30e0](https://github.com/onasunnymorning/domain-os/commit/f6d30e080a24f2772cf866a6ee35f83ccf6a2220))
* **dns:** publish glue only for hosts in the zone's bailiwick ([7e9f689](https://github.com/onasunnymorning/domain-os/commit/7e9f68948a754d28902da7d496d496d79f67ae4f))
* **dns:** publish glue only for hosts in the zone's bailiwick ([9e83b15](https://github.com/onasunnymorning/domain-os/commit/9e83b15dddb4b4d6b4e4ef1960740c3592242d6c))
* **domains:** create returns hosts with their addresses; register answers 409 when a nameserver changed ([c977c0e](https://github.com/onasunnymorning/domain-os/commit/c977c0eb80abd0e3a4290d601666fcee5dc43d14))
* **epp:** address the Copilot review of [#539](https://github.com/onasunnymorning/domain-os/issues/539) ([5914179](https://github.com/onasunnymorning/domain-os/commit/59141791708845565d73794a119b642f41a2fc5a))
* **epp:** read element values as validation saw them, past comments and PIs ([a6e9564](https://github.com/onasunnymorning/domain-os/commit/a6e9564e20ee1f5078dd8f3c0ce50a12318220c3))
* **epp:** refuse an extension element on a command it does not extend ([e66be80](https://github.com/onasunnymorning/domain-os/commit/e66be8012832a63777ba25e7e88741f04f532919))
* **escrow-import:** hold the QA report against the deposit's own figures ([0f6f008](https://github.com/onasunnymorning/domain-os/commit/0f6f008997fcdf5b2b447c5e865570ff42b1e87d))
* **escrow-import:** hold the QA report against the deposit's own figures ([98a516f](https://github.com/onasunnymorning/domain-os/commit/98a516f87655e24f3cc4d4573adf90224f7469c1))
* **escrow-import:** map the operator's reserved IDs to the importing TLD's accounts ([09eab02](https://github.com/onasunnymorning/domain-os/commit/09eab02bc366c9d1591391287939afa4a8f10144))
* **escrow-import:** map the operator's reserved IDs to the importing TLD's accounts ([c20014c](https://github.com/onasunnymorning/domain-os/commit/c20014c0245572b2888d8602b3742f03ceab3a9e))
* **escrow-import:** provision registrars whose deposit has a bare hostname or a non-ASCII int address ([4d584a2](https://github.com/onasunnymorning/domain-os/commit/4d584a20b7af7f6bf155275528dca9b5296e967f))
* **escrow-import:** provision registrars whose deposit has a bare hostname or a non-ASCII int address ([2523264](https://github.com/onasunnymorning/domain-os/commit/2523264b7f0efc61effe115373d103abdc7dd399))
* **escrow-import:** review fixes for the host name repair ([cd57914](https://github.com/onasunnymorning/domain-os/commit/cd579145b93ec65174714102a4b321ddd52ddd44))
* **escrow-import:** self-review fixes for the operator-account rule ([93b72ca](https://github.com/onasunnymorning/domain-os/commit/93b72ca3cc9a4c80b38f29595cb91d252a2d6d82))
* **escrow-import:** self-review fixes for the QA report checks ([e4b5bbb](https://github.com/onasunnymorning/domain-os/commit/e4b5bbb5cf0e292874f4db3523e5fef160493d24))
* **escrow:** cap the report's list of postal forms with blank fields ([3464ca4](https://github.com/onasunnymorning/domain-os/commit/3464ca47f56f661c732d5ea2abe1dd0256ef1030))
* **escrow:** cap the report's list of postal forms with blank fields ([5df6b28](https://github.com/onasunnymorning/domain-os/commit/5df6b28a7d676ecde878c9d4291b94857e3e426c))
* **escrow:** count acting registrars with a join, not a per-row subquery ([301fb98](https://github.com/onasunnymorning/domain-os/commit/301fb98a8560c44ffa893e5d6c8c0d9e7d887b43))
* **escrow:** drop a contact's pendingTransfer on import, clean deleted contacts' rows ([50c6ea8](https://github.com/onasunnymorning/domain-os/commit/50c6ea8144e6a8ade0ef6b7007a9557d8d7d39fa))
* **escrow:** fail `escrow analyze` on a file that is not a deposit ([13cc1b1](https://github.com/onasunnymorning/domain-os/commit/13cc1b1754196c395c096d147e372cd2fbf4f447))
* **escrow:** host flags follow all of a host's links; strict read of address-less hosts ([617c20c](https://github.com/onasunnymorning/domain-os/commit/617c20cb31cd162f2a7b6d143187a5033bc2720a))
* **escrow:** import contact postal info and statuses from the deposit ([b68c2d9](https://github.com/onasunnymorning/domain-os/commit/b68c2d9ac7d70e9ee578ec69cd958118df13cbad))
* **escrow:** import contact postal info and statuses; remove the JISC CLI ([d701285](https://github.com/onasunnymorning/domain-os/commit/d701285f8601ad5c703982338997884d8fae10ea))
* **escrow:** link to the staged host first, import a host's addresses twice ([b7cc97b](https://github.com/onasunnymorning/domain-os/commit/b7cc97b7581061ab3ede7b0cebba5ed0cae44962))
* **escrow:** stage a host's address, not its version, as the address ([3c61a0d](https://github.com/onasunnymorning/domain-os/commit/3c61a0d91c53dfb64137159d868f5ad96ae7fa16))
* **escrow:** stage a host's address, not its version, as the address ([017dfa0](https://github.com/onasunnymorning/domain-os/commit/017dfa0ca930aa741ffe2055e85653195d03d748))
* **escrow:** stage the deposit's DS records into staged.db ([#621](https://github.com/onasunnymorning/domain-os/issues/621)) ([4068cbe](https://github.com/onasunnymorning/domain-os/commit/4068cbe2ac97c422e1ed4202542a1f665ff2676f))
* **escrow:** staging accepts two hosts of one name for one registrar ([bf469e4](https://github.com/onasunnymorning/domain-os/commit/bf469e47219353597bec55b2331cdb30f994abfc))
* **explore:** findings of the self-review ([6deeddf](https://github.com/onasunnymorning/domain-os/commit/6deeddfc66552b9f9b4ccdfd0cdf22efad2d140b))
* **explore:** vary by Origin on every response, and limit before the method check ([cbd327d](https://github.com/onasunnymorning/domain-os/commit/cbd327db8621c2b6f9201d5ab65979a7a3df1b32))
* **frontend:** a long list in an inline chooser scrolls ([12f0b88](https://github.com/onasunnymorning/domain-os/commit/12f0b8826ee12e0da2eac21616b7271011d6aeab))
* **frontend:** a priced TLD no longer reads as not priced ([8cd9b1f](https://github.com/onasunnymorning/domain-os/commit/8cd9b1f93c85fb343fdad8386f3c4d106134a854))
* **frontend:** a share of nothing is no share, and a placeholder does not open its row ([1fb28b1](https://github.com/onasunnymorning/domain-os/commit/1fb28b1eb5764cbc34e24f70709b767db37c1711))
* **frontend:** a version's contents are not shown under another month ([b72cd96](https://github.com/onasunnymorning/domain-os/commit/b72cd96d9164993340d2e0d484aa2036c0efd39c))
* **frontend:** colour the stored reports page with design tokens ([1073369](https://github.com/onasunnymorning/domain-os/commit/1073369f50e015ecfac00418c2216391b87b3e3b))
* **frontend:** keep a page bar with tabs on one row from md up ([5daf036](https://github.com/onasunnymorning/domain-os/commit/5daf036075699c574f44b3bef97cbb17268862de))
* **frontend:** keep Explore search text out of session replay network names ([94e4323](https://github.com/onasunnymorning/domain-os/commit/94e4323abdfc5f0f1b1faac35377b82801a89cf8))
* **frontend:** neutral badges stay readable and hover states still respond ([71d9e61](https://github.com/onasunnymorning/domain-os/commit/71d9e61f5c3fe3bc0a7654e860ebb6132a66a1c1))
* **frontend:** operator figures read every TLD and are not shown as zero when unread ([a917d34](https://github.com/onasunnymorning/domain-os/commit/a917d34969223866e0b21a69018897f3c01856fc))
* **frontend:** operator figures read every TLD and are not shown as zero when unread ([39a24a9](https://github.com/onasunnymorning/domain-os/commit/39a24a9933f0179d3fc0ca249664d7092250334d))
* **frontend:** quotes in the currency's precision, encoded phase names, TLD-wide refresh on allocation ([243ab7f](https://github.com/onasunnymorning/domain-os/commit/243ab7f844a75d978a56409da532a2695fdb4cc5))
* **frontend:** registrars narrowed to a TLD show that TLD's figures ([79840d8](https://github.com/onasunnymorning/domain-os/commit/79840d856b78cd84659f5b453636ab7bbc1e4e0c))
* **frontend:** review fixes for the pinned header and glass tabs ([dedac48](https://github.com/onasunnymorning/domain-os/commit/dedac48de050669933d1edb4f88c7a0f3e440376))
* **frontend:** self-review fixes for the IANA directory tab ([fbbfda6](https://github.com/onasunnymorning/domain-os/commit/fbbfda67a07fe9f54fb1810076b780143af7eec6))
* **frontend:** the directory's search keeps every letter typed ([4fec1cb](https://github.com/onasunnymorning/domain-os/commit/4fec1cb352e0675d92c2a1f4020521f0c8f40579))
* **frontend:** the font variables sit on &lt;html&gt;, so :root tokens resolve ([d3ab532](https://github.com/onasunnymorning/domain-os/commit/d3ab5326f49ea3062cc30abe3349f250e17670a5))
* **frontend:** the operator's frame carries no staff tooling, and the brand stays in the workspace ([9e27580](https://github.com/onasunnymorning/domain-os/commit/9e2758018de5700d798896a4eac1c206bf9ac40f))
* **frontend:** the operators list reads every operator, not the first 50 ([0c96bfb](https://github.com/onasunnymorning/domain-os/commit/0c96bfb9a7d9ee14b1027265ce2af89e4a2a0ae2))
* **frontend:** update axios and es-toolkit for new high-severity advisories ([fbf2181](https://github.com/onasunnymorning/domain-os/commit/fbf2181be8dde1182b85814f2cfb22fbfc5dc508))
* **hosts:** transfer keeps stored host names, moves hosts in one statement ([046c4c6](https://github.com/onasunnymorning/domain-os/commit/046c4c63168a156205e0fdb4dce2c0366e33194a))
* **images:** move every runtime image to alpine:3.24.4 ([4139861](https://github.com/onasunnymorning/domain-os/commit/41398619fe8e3e76acf52b066e5b3b6d75aa245f))
* **images:** pin libxml2 &gt;= 2.13.9-r2 in the api and worker images ([dc51199](https://github.com/onasunnymorning/domain-os/commit/dc511991b5328b04fef611b15ef65b38f8d73639))
* **import:** refresh planner statistics before verifying hosts ([0645c2e](https://github.com/onasunnymorning/domain-os/commit/0645c2e7ee24ec12976097031e15226621a4b037))
* **import:** refresh planner statistics before verifying hosts ([52dddc7](https://github.com/onasunnymorning/domain-os/commit/52dddc737da92e4d4e0282b08290621942db7ec4))
* **launch:** a contact or host gone at allocation is a 409, however it surfaces ([4f4adc6](https://github.com/onasunnymorning/domain-os/commit/4f4adc692d76f957cbc8bf2a2efd63264143997b))
* **launch:** a decision rolls back with its event; the next page keeps its status ([bd9fb3c](https://github.com/onasunnymorning/domain-os/commit/bd9fb3c4e21b3a98240cafffe1dd99d1edaa799f))
* **launch:** a decision's transaction rolls back on a panic too ([6f4a806](https://github.com/onasunnymorning/domain-os/commit/6f4a806d12f502e721c4c866ef4b943aa91ef896))
* **launch:** a nameserver an application names is a link, and allocation checks it ([fb201c0](https://github.com/onasunnymorning/domain-os/commit/fb201c098294ca2fd27e9e81efd48b4443504994))
* **launch:** a validation outcome must say valid true or false ([d659c71](https://github.com/onasunnymorning/domain-os/commit/d659c71d6a17967dc5c491d18470c918caf567f9))
* **launch:** address the Copilot review of [#540](https://github.com/onasunnymorning/domain-os/issues/540) ([264d871](https://github.com/onasunnymorning/domain-os/commit/264d87180ba68f63be80d191dbda3dbe5beab55f))
* **lifecycle:** address the Copilot review of [#536](https://github.com/onasunnymorning/domain-os/issues/536) ([4247894](https://github.com/onasunnymorning/domain-os/commit/4247894328028ad96f283e0bb88bdab26d531d91))
* **lifecycle:** report held and skipped domains from the expiry activities ([1423967](https://github.com/onasunnymorning/domain-os/commit/142396705eb172b04442704062036bd65bb9efc7))
* **lifecycle:** report held and skipped domains from the expiry activities ([4083ae4](https://github.com/onasunnymorning/domain-os/commit/4083ae4521f68547856118b7358fc0f5d7356346))
* **lifecycle:** second Copilot round on [#536](https://github.com/onasunnymorning/domain-os/issues/536) ([a27d2e1](https://github.com/onasunnymorning/domain-os/commit/a27d2e1d34f84573f85dfc7d3a562cc6de33177c))
* **lifecycle:** the review's previously missed issues on [#536](https://github.com/onasunnymorning/domain-os/issues/536) ([0216020](https://github.com/onasunnymorning/domain-os/commit/02160207a6b036fa9ce4cda02bd900a59ba6d5ea))
* **phases:** address the Copilot review of [#537](https://github.com/onasunnymorning/domain-os/issues/537) ([7d0291d](https://github.com/onasunnymorning/domain-os/commit/7d0291d61a3ea0af0702c4b927d5cbe6a1a9877a))
* **pricing:** a locked renewal price holds on auto-renewal ([3ab915b](https://github.com/onasunnymorning/domain-os/commit/3ab915b85897455c760144eb5a1fcfe044e446b0))
* **purge:** purge a domain with any number of hosts, tombstone in the transaction ([bd933de](https://github.com/onasunnymorning/domain-os/commit/bd933deec2fd7f2f429b72e22745b46413893ec1))
* **purge:** purge a domain with any number of hosts; tombstone in the purge's transaction ([394b962](https://github.com/onasunnymorning/domain-os/commit/394b962a5ea7e7a6280550e19bea0fd022cc7061))
* **reference:** a kind with nothing stored is not stopped by its first gap ([ed82382](https://github.com/onasunnymorning/domain-os/commit/ed8238266cbd2d490ab4871c5628c85fb66070c2))
* **reference:** add the report month check on Postgres only ([348aeda](https://github.com/onasunnymorning/domain-os/commit/348aeda476bf6fb8ef4e02c1d8304161d6b66ac4))
* **reference:** close the self-review findings on report storage ([3210769](https://github.com/onasunnymorning/domain-os/commit/321076909736e7049bdacdef9f1b6d3c9736aa97))
* **reference:** close the self-review findings on the Explore comparison ([f89818b](https://github.com/onasunnymorning/domain-os/commit/f89818b42a9df68bd87996052fd4e5b573b0af51))
* **reference:** close the self-review findings on the report fetcher ([39afdd5](https://github.com/onasunnymorning/domain-os/commit/39afdd5a9ce9b906d14fd6c15cc190baf05a522c))
* **reference:** close three gaps the review of peer links found ([380958d](https://github.com/onasunnymorning/domain-os/commit/380958d0f13a58ce735d53d6152a13136f8b7bec))
* **reference:** findings of the self-review ([4146301](https://github.com/onasunnymorning/domain-os/commit/4146301d669481ba31f04d80a6d4fff571e04ce0))
* **reference:** five review findings on the Public Suffix List source ([d4f27f7](https://github.com/onasunnymorning/domain-os/commit/d4f27f746021225d59e96b1aaa26bd1a6b71d5ce))
* **reference:** keep ICANN's warning in view and stop offering a gTLD twice ([639b139](https://github.com/onasunnymorning/domain-os/commit/639b1396d26e086671f7bf51cd65531784307caf))
* **reference:** keep the stored set safe from an empty or oddly shaped file ([889443c](https://github.com/onasunnymorning/domain-os/commit/889443c99ba26d45ab41e3a0104b542b6356ea3b))
* **reference:** make the operator step say only what it knows ([d802ca6](https://github.com/onasunnymorning/domain-os/commit/d802ca60608e4ac7d99a02c3c366c03b87aa2226))
* **reference:** own refusal for an out-of-order list, isolated concurrent tests ([dead6f9](https://github.com/onasunnymorning/domain-os/commit/dead6f91e7aeb4c3dba1b990c6865935a7573283))
* **reference:** read the activity report's two older layouts ([868e8ee](https://github.com/onasunnymorning/domain-os/commit/868e8ee631fcf1b452d22612b70e15f57a0e63a9))
* **reference:** replace the IANA registrar list and Spec 5 labels atomically, and refuse a truncated list ([b911536](https://github.com/onasunnymorning/domain-os/commit/b9115368aa4ef5717a97834692a2cee8187a46ee))
* **reference:** replace the IANA registrar list and Spec 5 labels atomically, and refuse a truncated list ([3822d41](https://github.com/onasunnymorning/domain-os/commit/3822d41617466ecb3d97710893740b32958a39ea))
* **reference:** review fixes for the IANA walk, its records and the workflow change ([376e7c5](https://github.com/onasunnymorning/domain-os/commit/376e7c5340c5ea23d6837df3e61eeb6b241ed154))
* review round 2 on registrar families (rolling deploy, rollback, create retry) ([690cfd4](https://github.com/onasunnymorning/domain-os/commit/690cfd40bd38b4ee4006a7b7779fab1e52a1356a))
* review round 2 on the family catalogue (batched members, fresh suggestions, retry) ([9efc83b](https://github.com/onasunnymorning/domain-os/commit/9efc83b02504f509a54dbf1131696d8f8b630b7f))
* review round 3 on registrar families (policy-only edits, one read, form states) ([e400e9b](https://github.com/onasunnymorning/domain-os/commit/e400e9b3c36c342af75e515f69823bbd0bb12daa))
* review round on family identity (one snapshot for a registrar's family, unknown is not none) ([ef5c633](https://github.com/onasunnymorning/domain-os/commit/ef5c633147ec8a60a7d3c765e8b620a7bac6c742))
* review round on registrar families (additive migration, limited-family permission, strict save) ([2083690](https://github.com/onasunnymorning/domain-os/commit/2083690cde5c28d4f65bb72e11c84146c928115e))
* review round on the evidence model (bundle expiry, CRL issuer, registrar copy, reporting state) ([f1e3642](https://github.com/onasunnymorning/domain-os/commit/f1e36424c29dc003f4ba04872a8381422798599c))
* review round on the family catalogue (moves, dropped groups, one snapshot) ([b80cffb](https://github.com/onasunnymorning/domain-os/commit/b80cffb4d5397151efb74704697e919f89a7c468))
* review round on the family report (one snapshot, zero members, every TLD, always shown) ([05fe4b0](https://github.com/onasunnymorning/domain-os/commit/05fe4b0fdfccd10e6554cdb82f0ba9fcdc872059))
* review round on the launch plan (serialized writes, two-step shortening, 400s, unnamed claims) ([72388aa](https://github.com/onasunnymorning/domain-os/commit/72388aa77b873f6bd13827ab8e540c5be2dd640d))
* second review round on the launch plan (every phase write locked, twelve calendar months, leftover claims rows refuse) ([67ae45b](https://github.com/onasunnymorning/domain-os/commit/67ae45b2b971700fb0f992ce7f60684e509665d2))
* the claims notice check uses the calendar cutoff ([1ea047c](https://github.com/onasunnymorning/domain-os/commit/1ea047c8149172d88cbbd65b8fda3cb2e217162a))
* the create-retry notice links to the family's new route ([9b4c9a4](https://github.com/onasunnymorning/domain-os/commit/9b4c9a445eb43e71d6f4e1420edcb4a710b725e6))
* the family policy backfill and the foreign keys run as one locked transaction ([c0a91e0](https://github.com/onasunnymorning/domain-os/commit/c0a91e020ae0d6e485cee7de6ae16678d0daaf11))
* the report's TLD selector lists TLDs without counting their domains ([bd24281](https://github.com/onasunnymorning/domain-os/commit/bd242816a6e54fb4fe70f317d993acc317c0f2f7))
* the TLD list's next-page link keeps its filter apart from the cursor ([2b1d673](https://github.com/onasunnymorning/domain-os/commit/2b1d67337f4136a12fc9c0098cb806a2319135f9))
* the TLD lock does not block domain inserts (FOR NO KEY UPDATE) ([6da8547](https://github.com/onasunnymorning/domain-os/commit/6da8547e8ed85ee0c759511ff1318976dc7f25fd))
* the TMCH test date has one writer, and trademark evidence is read by the whole ROID ([827963e](https://github.com/onasunnymorning/domain-os/commit/827963e9902562ea10d53708537120edb13d1010))
* **tilt:** admin-init waits until the admin API answers ([89dd997](https://github.com/onasunnymorning/domain-os/commit/89dd9979f8dc67a8f98dd1c3a2484617f3387ce1))
* **tilt:** admin-init waits until the admin API answers ([d5464c6](https://github.com/onasunnymorning/domain-os/commit/d5464c6d4baef4330337fcb18969f4cb39be703b))
* **tilt:** ignore .claude/ so a new worktree does not restart services ([764c16f](https://github.com/onasunnymorning/domain-os/commit/764c16f8ed416799a79b574ddf842dc447d22a2c))
* **tilt:** ignore .claude/ so a new worktree does not restart services ([27e373c](https://github.com/onasunnymorning/domain-os/commit/27e373c418b8586fbf33a5e192e77d86bd483e1f))
* **tmch:** review findings: credentials make the feed, decide under the lock, tolerate bad rows ([27686a6](https://github.com/onasunnymorning/domain-os/commit/27686a6700a56aac630ffed097281a393029b91b))
* trademark records refuse another object's ROID on write, the test date is kept to the second, and the report index includes the ID ([ab8561c](https://github.com/onasunnymorning/domain-os/commit/ab8561c88c9086a688952f8618115b5327ad3fd2))
* **transfer:** keep the gaining registrar's own contacts, clear a role whose contact is gone ([068107c](https://github.com/onasunnymorning/domain-os/commit/068107c2cc0db2e942bc32085d02a808ecb70050))
* **transfer:** tell the losing registrar which hosts lost addresses; domain create locks the hosts it links ([acead32](https://github.com/onasunnymorning/domain-os/commit/acead3270273f84c47f7ef344edc74a2546ed0de))
* **ui:** keep the TLD wizard open after an operator's first TLD ([25eaf46](https://github.com/onasunnymorning/domain-os/commit/25eaf463ba7412d5de69352885252effbcbe3743))
* **workflows:** a missing workflow is a 404, and a failed request logs one warning ([429ecf3](https://github.com/onasunnymorning/domain-os/commit/429ecf30ed0807c6b6f72710e66de62b682be18c))
* **workflows:** a missing workflow is a 404, and a failed request logs one warning ([47313b9](https://github.com/onasunnymorning/domain-os/commit/47313b9d107d4e180c6ae489f64f17726d48736f))
* **workflows:** drop a restored override whose registrar is gone ([3726dd6](https://github.com/onasunnymorning/domain-os/commit/3726dd629396650f5dbdbfe3dc2554a9de44ce61))
* **workflows:** keep Create in view in the registrar override table ([c9d6f6c](https://github.com/onasunnymorning/domain-os/commit/c9d6f6cc8695cc2b83801ac20eeb071828addc6e))
* **workflows:** keep Create in view in the registrar override table ([db47667](https://github.com/onasunnymorning/domain-os/commit/db47667014bba3495f495a07d7d1869bbb19d420))
* **workflows:** remember registrar override choices across navigation ([2559e9f](https://github.com/onasunnymorning/domain-os/commit/2559e9f431ae1b5106890461e105efb00b2e38fb))
* **workflows:** remember registrar override choices across navigation ([3bf7c88](https://github.com/onasunnymorning/domain-os/commit/3bf7c88db154a641eb17290b6b408ad3598795da))


### Performance Improvements

* **escrow-import:** index the staged links in the order the linker reads them ([2b06cd2](https://github.com/onasunnymorning/domain-os/commit/2b06cd2dd14b2a8c7ce1231a335471f4dee2f93c))
* **escrow-import:** index the staged links in the order the linker reads them ([0ccd074](https://github.com/onasunnymorning/domain-os/commit/0ccd07423c0ee873d3e06d0bf265ccee33e7b43d))
* **launch:** index the columns the contact and host link counts read ([281336b](https://github.com/onasunnymorning/domain-os/commit/281336be81a1d34449ab605c34577da2f7aa6752))

## [0.13.0](https://github.com/onasunnymorning/domain-os/compare/v0.12.0...v0.13.0) (2026-10-24)


### Features

* **dnssec:** DS records on domains, published and offered over EPP (Phase 4c) ([8ef89f8](https://github.com/onasunnymorning/domain-os/commit/8ef89f8005ac55bbd2ebd9bd9874417a2a8effa6))
* domain events in their change's transaction; EPP events and lockout lift ([6817858](https://github.com/onasunnymorning/domain-os/commit/681785850a65b8c3335f75236c3d5c5c31277f0d))
* **domain:** one RFC 9154 transfer-code rule on every path ([ae1881f](https://github.com/onasunnymorning/domain-os/commit/ae1881fb5b796d90acae79dc6a263349689b3c23))
* **epp:** alert rules, Grafana dashboard and operator runbook (Phase 7a) ([d69376d](https://github.com/onasunnymorning/domain-os/commit/d69376db1efcc3ac6ac7d1b25ed8e5b3f870a41d))
* **epp:** authenticate logins against registrar credentials (Phase 2b) ([3d4f749](https://github.com/onasunnymorning/domain-os/commit/3d4f74963b071ce5877f2e0dcd01091f127969c6))
* **epp:** authenticate logins against registrar credentials (Phase 2b) ([e9e3206](https://github.com/onasunnymorning/domain-os/commit/e9e3206e05ff5dfd7fb9c34a11bd3bc0a209acc9))
* **epp:** cluster-wide session registry, caps and admin kill (Phase 3) ([8eec6e4](https://github.com/onasunnymorning/domain-os/commit/8eec6e4094043e290509fd514c70b59695f8de68))
* **epp:** cluster-wide session registry, caps and admin kill (Phase 3) ([1c109be](https://github.com/onasunnymorning/domain-os/commit/1c109be2d218ba627f49a44fd190919306132a6b))
* **epp:** command pipeline, schema validation, audit log and domain check (Phase 4a) ([7809f96](https://github.com/onasunnymorning/domain-os/commit/7809f96aad306f79d5141733e5d8298846065fff))
* **epp:** command rates and the daily create quota (Phase 5b) ([254efda](https://github.com/onasunnymorning/domain-os/commit/254efda74e4aaf0f2d25e966b41e9ac101ab245a))
* **epp:** credential model, storage and admin API (Phase 2a) ([0b7a9a7](https://github.com/onasunnymorning/domain-os/commit/0b7a9a70d4f1cdb05ab7becabca5af18ae0e6f99))
* **epp:** credential model, storage and admin API (Phase 2a) ([ad09c69](https://github.com/onasunnymorning/domain-os/commit/ad09c696dc70017c2270e7bfac1e380a4fe6483b))
* **epp:** domain info and create with ADR 0006 checks, RGP statuses (Phase 4b) ([d07e9f0](https://github.com/onasunnymorning/domain-os/commit/d07e9f01f6a6a5a24fccd4fd3694ea14e4111aee))
* **epp:** domain transfer and the poll queue (Phase 4h-2) ([12b3009](https://github.com/onasunnymorning/domain-os/commit/12b3009ad5027588d8260b03b22a67a76d203111))
* **epp:** domain transfer and the poll queue (Phase 4h-2) ([7366b35](https://github.com/onasunnymorning/domain-os/commit/7366b3595f93d8655cc5c5a222a0ae1b39f509bf))
* **epp:** failed-create budget and daily create counts (Phase 6a) ([c11f820](https://github.com/onasunnymorning/domain-os/commit/c11f8206e20b1b63dde737ce74ba3f16aae14346))
* **epp:** fair queueing on the create path (Phase 6b) ([d89fbec](https://github.com/onasunnymorning/domain-os/commit/d89fbec09d25cd91e1fd11fded9c83fb34779304))
* **epp:** lapsed-restore poll message; imports start the RGP end of life ([06fdffa](https://github.com/onasunnymorning/domain-os/commit/06fdffac884159065e025ba3dfee2e0518edf4aa))
* **epp:** list and lift failed-create suspensions ([5c7b012](https://github.com/onasunnymorning/domain-os/commit/5c7b0127139226f778c4b05ba4ee61c172eafdda))
* **epp:** load and drop simulation tool, and fuzz tests (Phase 7b) ([ea2a6eb](https://github.com/onasunnymorning/domain-os/commit/ea2a6ebe6e9d9304d3a7df093cfe8acf1caa2258))
* **epp:** Phase 1 transport and session layer ([9163c66](https://github.com/onasunnymorning/domain-os/commit/9163c668285925951e6db11f400c05003e96afe6))
* **epp:** Phase 1 transport and session layer ([eeee2e5](https://github.com/onasunnymorning/domain-os/commit/eeee2e515a0ac9512a7f5b3eac3b8fc55df62ae8))
* **epp:** Phase 4e — host commands (RFC 5732) ([25d76b6](https://github.com/onasunnymorning/domain-os/commit/25d76b67d518114119c079800c99c21995554046))
* **epp:** Phase 4e — host commands (RFC 5732) ([01339fb](https://github.com/onasunnymorning/domain-os/commit/01339fb70f4f040c5b60eb1170ac0afac7aa8fc1))
* **epp:** Phase 4f — contact commands (RFC 5733) ([d7842e1](https://github.com/onasunnymorning/domain-os/commit/d7842e16cfffefb704a4a8080dbacdfb691dc9dc))
* **epp:** Phase 4f — contact commands (RFC 5733) ([2da2639](https://github.com/onasunnymorning/domain-os/commit/2da263918ba73c6407ba007079cf7c6713f8e3d2))
* **epp:** Phase 4g — domain update, renew and delete ([14f4947](https://github.com/onasunnymorning/domain-os/commit/14f49473f248bf8ef5e6523cab118280eb1793f9))
* **epp:** Phase 4g — domain update, renew and delete ([e8b80dd](https://github.com/onasunnymorning/domain-os/commit/e8b80ddf0ddcc5a0310e9ee8c7e2521a7cbce9fb))
* **epp:** policy engine, named policies and registrar families (Phase 5a) ([554aa49](https://github.com/onasunnymorning/domain-os/commit/554aa492ee0f7bd902552926c636c681d13791dd))
* **epp:** policy engine, named policies and registrar families (Phase 5a) ([640181b](https://github.com/onasunnymorning/domain-os/commit/640181b88e64a5e2c4e01f9a4e23dc739921a526))
* **epp:** record login suspensions as outbox events ([63bbc9d](https://github.com/onasunnymorning/domain-os/commit/63bbc9de72bc69bf6f4f08b5f48f9bbc03607af0))
* **epp:** RFC 9154 secure authorization information for domains (Phase 4h-1) ([1bb1e60](https://github.com/onasunnymorning/domain-os/commit/1bb1e6098601b2906d25ecb355035bdab004c0d8))
* **epp:** RFC 9154 secure authorization information for domains (Phase 4h-1) ([f0ed86b](https://github.com/onasunnymorning/domain-os/commit/f0ed86b3cd7bf17ba7980409c632cf23216c53d6))
* **epp:** RGP restore, request and report (Phase 4i-2) ([30ff34f](https://github.com/onasunnymorning/domain-os/commit/30ff34fe22616a3a9c693e3bbbfe49f4f2e24cd3))
* **epp:** RGP restore, request and report (Phase 4i-2) ([26b1ce7](https://github.com/onasunnymorning/domain-os/commit/26b1ce788257e51b33af354eaefd80ba57c5cd95))
* **epp:** transfer auto-approval loop (Phase 4i-1) ([2ad01cf](https://github.com/onasunnymorning/domain-os/commit/2ad01cf7efc5c4f1f3971af1e62e3094c5195c40))
* **epp:** transfer auto-approval loop (Phase 4i-1) ([c22ef45](https://github.com/onasunnymorning/domain-os/commit/c22ef4577396efd6e7490ebc6b1378f22b2c772f))
* **escrow:** carry DS records through the bulk import ([dac0c08](https://github.com/onasunnymorning/domain-os/commit/dac0c083f8f7c148912118aa4680a8518732141d))
* **escrow:** enforce pinned RDE XML schemas at runtime so EVE PASS means conformant ([04adf60](https://github.com/onasunnymorning/domain-os/commit/04adf60813f1dfe41e96693f1b6df1ee7c70928e))
* **escrow:** enforce the pinned RDE XML schemas at runtime so PASS means conformant ([e710cc0](https://github.com/onasunnymorning/domain-os/commit/e710cc0e10d3ca32e19613cb3b2e133c89c74259))
* **escrow:** persist the importer's run report in the escrow workflow ([3e65268](https://github.com/onasunnymorning/domain-os/commit/3e65268842458bda562225c0f8d7e852c1e077ff))
* **lifecycle:** randomised release in the purge loop (Phase 6c) ([8f54b29](https://github.com/onasunnymorning/domain-os/commit/8f54b29d4ffcd04bd67cc69976873db938b381c5))
* **roid:** repository ID from configuration, guarded per installation (Phase 4d) ([d675c03](https://github.com/onasunnymorning/domain-os/commit/d675c03bf751dc6acb997fe36a58f84a151f2fa7))
* **roid:** repository ID from configuration, stored with each object (Phase 4d) ([b364c49](https://github.com/onasunnymorning/domain-os/commit/b364c4916286572c6ec81d121ebf089dc99504f9))


### Bug Fixes

* **api:** admin domain update writes only over the version read ([21f12ea](https://github.com/onasunnymorning/domain-os/commit/21f12ea261a4e840652d602b0912be278ebba100))
* **api:** the admin domain update writes only over the version read ([acd46d4](https://github.com/onasunnymorning/domain-os/commit/acd46d4b2cc4930c04703301ac98c95d2f843d42))
* clear new npm audit and Trivy findings (follow-redirects, Go 1.26.10, klauspost/compress) ([c5a04f1](https://github.com/onasunnymorning/domain-os/commit/c5a04f1fa4051a7af289ac5b0912697b0dea5cb9))
* **deps:** bump Go to 1.26.10 and klauspost/compress to 1.18.7 for Trivy ([0e8a355](https://github.com/onasunnymorning/domain-os/commit/0e8a355d21bec5e2a8eb01684f130d12e490d218))
* **deps:** bump Go toolchain to 1.26.9 and refresh api image tiff ([d645b29](https://github.com/onasunnymorning/domain-os/commit/d645b291e416a1c1019b8d5a3db8b0b48b8775a2))
* **deps:** bump golang.org/x/net to v0.60.0 for CVE-2026-78669 ([17bed70](https://github.com/onasunnymorning/domain-os/commit/17bed70286169196d2a4a519692621cb727fc7ac))
* **deps:** bump golang.org/x/net to v0.60.0 to clear the Trivy HIGH failing the image builds ([f05821f](https://github.com/onasunnymorning/domain-os/commit/f05821f0828ddcb7137ed06faf048f96c04d7620))
* **dnssec:** address review of Phase 4c ([0b9acb9](https://github.com/onasunnymorning/domain-os/commit/0b9acb9553d6f5a20cb8f5988073c3bd48ccffde))
* **docker:** take the libexpat and pcre2 fixes in the API image ([92dab5e](https://github.com/onasunnymorning/domain-os/commit/92dab5e1de69a8a3d5109c0ca9b39f03ef608042))
* **domain:** an update prohibition no longer blocks a delete ([fdf80ea](https://github.com/onasunnymorning/domain-os/commit/fdf80ea70454b51db7bc65e83c9f57f77f7591ea))
* **entities:** keep trailing dots in NormalizeString ([be0dab8](https://github.com/onasunnymorning/domain-os/commit/be0dab86e61778300c5fd31edf7eec5e2d8fa164))
* **entities:** keep trailing dots in NormalizeString ([b51347d](https://github.com/onasunnymorning/domain-os/commit/b51347d31bd11935e5021ab82323d45e1948e984))
* **epp:** address review of Phase 2b ([41cce23](https://github.com/onasunnymorning/domain-os/commit/41cce23c0d0cf479b34fcc5d4c0dd50a23c1bad2))
* **epp:** address review of Phase 3 ([8cd4605](https://github.com/onasunnymorning/domain-os/commit/8cd4605a525ba3cec994bb5b4ecdb98ff62e887d))
* **epp:** address review of Phase 4a ([63458c6](https://github.com/onasunnymorning/domain-os/commit/63458c6d3542b707ecc46c999123431eab0bbec8))
* **epp:** address review of Phase 4b ([6d90d15](https://github.com/onasunnymorning/domain-os/commit/6d90d15e96b07b73c520e10ebc93deab27b84b13))
* **epp:** address review of Phase 4e ([f6bad38](https://github.com/onasunnymorning/domain-os/commit/f6bad384a547646b4a55543cabcfb25081eb31ef))
* **epp:** address review of Phase 4f ([006f4c6](https://github.com/onasunnymorning/domain-os/commit/006f4c64697b43b80a08d7ceaff2008c29b7288a))
* **epp:** address review of Phase 4g ([f071f82](https://github.com/onasunnymorning/domain-os/commit/f071f8264d11de616c17c77671a8ce29215ac1a2))
* **epp:** alert review fixes (Phase 7a) ([5c96efe](https://github.com/onasunnymorning/domain-os/commit/5c96efed38819dad13589e36c26fbb764e6fb20b))
* **epp:** apply &lt;newPW&gt; only after the session is admitted ([f68e373](https://github.com/onasunnymorning/domain-os/commit/f68e3736a52b89674d3a26691e5d0e1cd8e50ad2))
* **epp:** create queue review fixes (Phase 6b) ([5c92a4a](https://github.com/onasunnymorning/domain-os/commit/5c92a4aa5d4a76fb95b5559d55cf5b93c5bac79e))
* **epp:** eppload review fixes (Phase 7b) ([662e46d](https://github.com/onasunnymorning/domain-os/commit/662e46d7d783e49f63654359f7b2fd753b940f56))
* **epp:** failed-create review fixes (Phase 6a) ([7025edd](https://github.com/onasunnymorning/domain-os/commit/7025edd6d7b4ee157fa8baa9c745cb26b744666f))
* **epp:** policy review fixes; probation limits (Phase 5a) ([1529a36](https://github.com/onasunnymorning/domain-os/commit/1529a3621787685fef6b680491434b454f38b975))
* **epp:** rate refusals are 2306 with a reason; repeated ones close (Phase 5b) ([4ec61ef](https://github.com/onasunnymorning/domain-os/commit/4ec61ef64b3a601f4873578e401b0ac683ca99b1))
* **epp:** rate review fixes (Phase 5b) ([030f851](https://github.com/onasunnymorning/domain-os/commit/030f85160af08da498aefe779ebfea8668f73652))
* **epp:** restore review fixes (Phase 4i-2) ([49a165d](https://github.com/onasunnymorning/domain-os/commit/49a165d925f971da4138b836652e7d79e3a628ab))
* **epp:** review fixes for domain transfer (Phase 4h-2) ([2ea791b](https://github.com/onasunnymorning/domain-os/commit/2ea791ba345f2bc7fada6c4ee65a8037594f0a05))
* **epp:** review fixes for RFC 9154 transfer codes ([1f6c4d3](https://github.com/onasunnymorning/domain-os/commit/1f6c4d377a12d4ba1332b6f0833263e7781b2d6a))
* **epp:** transfer approval sweep cannot be held up; trace IDs (Phase 4i-1) ([87c392c](https://github.com/onasunnymorning/domain-os/commit/87c392c60543a28f8aaa96c5be288ba237d56c6d))
* **escrow:** resume ingest phases from a parsed heartbeat cursor ([f3aaa6d](https://github.com/onasunnymorning/domain-os/commit/f3aaa6dd016988dea48eeb85b17b4cb915d84cb7))
* **escrow:** resume ingest phases from a parsed heartbeat cursor ([0425cfe](https://github.com/onasunnymorning/domain-os/commit/0425cfe08504aaf9c5eca5d71b6d4bee64d870fe))
* **escrow:** start over from legacy hosts and domains cursors ([c8e69b4](https://github.com/onasunnymorning/domain-os/commit/c8e69b4530a436972b0adf414a3d7f33242217b7))
* **events:** redact authInfo before it reaches the outbox ([a30013e](https://github.com/onasunnymorning/domain-os/commit/a30013ed5d2a0f4d0eefd14756bee7b3679c3767))
* **events:** redact authInfo before it reaches the outbox ([5816248](https://github.com/onasunnymorning/domain-os/commit/58162483f9f9e00943370b29b0555e0fb3804e97))
* **frontend:** bump follow-redirects to 1.16.1 for the npm audit gate ([7efd129](https://github.com/onasunnymorning/domain-os/commit/7efd129e0dd881f109b7e5204172233f04e6b9cb))
* **frontend:** patch next 15.5.28 and dompurify 3.4.17 for audit gate ([19780c6](https://github.com/onasunnymorning/domain-os/commit/19780c6e6a0647566c3fe3544729c3f6b30bf0af))
* **frontend:** patch next 15.5.28 and dompurify 3.4.17 to clear the audit gate ([47703a5](https://github.com/onasunnymorning/domain-os/commit/47703a5f71dfd309af28c959ecd396b88538a230))
* **frontend:** upgrade mermaid to 12.2 to clear the katex advisory ([8d6445a](https://github.com/onasunnymorning/domain-os/commit/8d6445a16360ab42e45f0b4d532b6e3ca9d6aa10))
* **frontend:** upgrade mermaid to 12.2 to clear the katex advisory ([c643680](https://github.com/onasunnymorning/domain-os/commit/c643680e0afc650e058f4f79b200f560cd0e1abd))
* **frontend:** zod 4.6.6 for GHSA-mrhx-c7xc-m3w5 ([9414417](https://github.com/onasunnymorning/domain-os/commit/94144176a5ccc7f2e3c7b66a333ec9a17e410386))
* **lifecycle:** release review fixes (Phase 6c) ([7d38647](https://github.com/onasunnymorning/domain-os/commit/7d386470d05a2880bb9b21a1ec0c105b86e14556))
* **rdevalidate:** stop mislabeling contact rejections as a bad contact type ([ab57ec9](https://github.com/onasunnymorning/domain-os/commit/ab57ec9c8192f30f78ef87745e4db5798dadaef8))
* **rdevalidate:** stop mislabeling contact rejections as a bad contact type ([7f9e7cb](https://github.com/onasunnymorning/domain-os/commit/7f9e7cb415b2936e5cbba4b972e86225d99923b6))
* review fixes for domain transactions, lockouts and suspensions ([35b045a](https://github.com/onasunnymorning/domain-os/commit/35b045a2ddaad53bed6d031667a82076b81dd9b8))
* **roid:** address review of Phase 4d ([7915e5e](https://github.com/onasunnymorning/domain-os/commit/7915e5ed4850d02b9217107e5d3bc3b85c2b941f))
* **roid:** pass the repository ID to the DS-records importer test from main ([de0c624](https://github.com/onasunnymorning/domain-os/commit/de0c624fa2cf8b2f5a7fdb8f05115df3b513fd57))
* stop sync-registrars re-announcing registrars it never creates ([e2ea12c](https://github.com/onasunnymorning/domain-os/commit/e2ea12ce87113ee12c51e6c8b4a234a678a88489))
* stop sync-registrars re-announcing registrars it never creates ([b6f68df](https://github.com/onasunnymorning/domain-os/commit/b6f68df44714a5f4fe52dd6c17a55d0b8a7759be))

## [0.12.0](https://github.com/onasunnymorning/domain-os/compare/v0.11.0...v0.12.0) (2026-10-04)


### Features

* **escrow:** validate deposits that arrive over sFTP ([4cec120](https://github.com/onasunnymorning/domain-os/commit/4cec12037c70d0e2e0451f4146bae08ca958645a))
* **escrow:** validate deposits that arrive over sFTP ([85ac62a](https://github.com/onasunnymorning/domain-os/commit/85ac62a9224c43aecc5fa14dac18b59506623074))


### Bug Fixes

* **make:** run test-integration under its own compose project ([de49d0d](https://github.com/onasunnymorning/domain-os/commit/de49d0da16c31752593459c50969e22901a1a668))
* **make:** run test-integration under its own compose project ([213f25f](https://github.com/onasunnymorning/domain-os/commit/213f25fe53ec7cd7852e280d2bd219d65fad9960))
* **tilt:** let worktrees share the main local stack, and fix the frontend's env ([d3b5897](https://github.com/onasunnymorning/domain-os/commit/d3b5897555e29eed92569d34a8c31d9d976f332e))
* **tilt:** let worktrees share the main local stack, and fix the frontend's env ([6768172](https://github.com/onasunnymorning/domain-os/commit/6768172888806d91c3d80e989f1207511939995a))

## [0.11.0](https://github.com/onasunnymorning/domain-os/compare/v0.10.0...v0.11.0) (2026-10-03)


### Features

* **escrow:** generate synthetic RDE deposits as .xml.gz ([b7c874b](https://github.com/onasunnymorning/domain-os/commit/b7c874b480ef5b38180930dfa148e517a8f33cbd))
* **escrow:** generate synthetic RDE deposits as .xml.gz ([a2dab92](https://github.com/onasunnymorning/domain-os/commit/a2dab92fb6b7f1000c9f00c6bc412b1c24d2b98c))
* **frontend:** per-contact policy dropdowns in phase create wizard ([62936f1](https://github.com/onasunnymorning/domain-os/commit/62936f1db9fc30b79dcf8b0057b99356c367341c))
* **frontend:** stamp version and commit into the UI at build time ([f22530c](https://github.com/onasunnymorning/domain-os/commit/f22530c8cc13240a5a05d848f825972e3cedce77))
* **frontend:** stamp version and commit into the UI at build time ([710efd3](https://github.com/onasunnymorning/domain-os/commit/710efd30a483b9b07c34d14a41834ddea9828d6b))


### Bug Fixes

* **frontend:** drop .env.local un-ignore rule from .gitignore ([f8e9fea](https://github.com/onasunnymorning/domain-os/commit/f8e9feafe0a4e73704c3e5df04cebe906eb72a6f))
* **frontend:** stop tracking .env.local ([e5c4f24](https://github.com/onasunnymorning/domain-os/commit/e5c4f24d8d4d694837a48583146dcf046eda9ee4))
* **frontend:** stop tracking .env.local ([91268ad](https://github.com/onasunnymorning/domain-os/commit/91268ad3b7361bddd2f0b642a71a50e1b8fd2a29))

## [0.10.0](https://github.com/onasunnymorning/domain-os/compare/v0.9.0...v0.10.0) (2026-10-02)


### Features

* **db:** one migrator, guarded consumers - `ryAdminAPI migrate` and a schema_version guard ([7f74ab6](https://github.com/onasunnymorning/domain-os/commit/7f74ab6cfeca51d4ef55eb04344ff9461fdfd3d4))
* **db:** one migrator, guarded consumers - ryAdminAPI migrate + schema_version guard ([b2e3561](https://github.com/onasunnymorning/domain-os/commit/b2e35613c890ec7ffcf435be22b2aebe0919ac63))


### Bug Fixes

* **db:** satisfy gocritic in the schema guard and migrate paths ([6f77fbc](https://github.com/onasunnymorning/domain-os/commit/6f77fbc313f011b90d0cc05b12ef8cbd056ed763))
* **deps:** bump axios to ^1.20.0 and audit-fix brace-expansion ([403b0bf](https://github.com/onasunnymorning/domain-os/commit/403b0bf3c726662c0255450bcfcf92c04c6560aa))
* **docker:** bump runtime base to alpine:3.21.8 to pick up OpenSSL/Python fixes ([34a7130](https://github.com/onasunnymorning/domain-os/commit/34a713074fbc4be8ce8da08d2e979bdacef96a9d))

## [0.9.0](https://github.com/onasunnymorning/domain-os/compare/v0.8.4...v0.9.0) (2026-09-29)


### Features

* confine registry deletes to the operator that runs the TLD ([#415](https://github.com/onasunnymorning/domain-os/issues/415), INV-02) ([a72a9a5](https://github.com/onasunnymorning/domain-os/commit/a72a9a57b4f7461024d775c3f9f5228d7570da0a))
* confine registry deletes to the operator that runs the TLD ([#415](https://github.com/onasunnymorning/domain-os/issues/415)) ([2754504](https://github.com/onasunnymorning/domain-os/commit/2754504c0f12adebe6de08a1f0be9f0b217b42cf))
* **db:** constrain a domain or NNDN name to the TLD it is filed under ([#415](https://github.com/onasunnymorning/domain-os/issues/415)) ([30ae8d8](https://github.com/onasunnymorning/domain-os/commit/30ae8d8f0350b8d2c3832baaa4d69f0db270a77a))
* **dev:** one-command local environment ([2bf866b](https://github.com/onasunnymorning/domain-os/commit/2bf866bdceeca62fd90f090b84aa16f0cc907e51))
* **dev:** one-command local environment ([ed85217](https://github.com/onasunnymorning/domain-os/commit/ed85217ecaa425a1f13c39bdfb2be0c88e32f328))
* **entities:** require a domain or NNDN to name the TLD it is filed under ([#415](https://github.com/onasunnymorning/domain-os/issues/415)) ([078d6f9](https://github.com/onasunnymorning/domain-os/commit/078d6f9f8c374c651759670b0c0d659e4187bf48))
* **escrow:** align the language an operator reads, and draw the deposit ([#429](https://github.com/onasunnymorning/domain-os/issues/429)) ([640ee61](https://github.com/onasunnymorning/domain-os/commit/640ee613ad2b0fe86c88f272e020c77925f921e4))
* **escrow:** name sanitized derivatives after their suffix and watermark ([021ab70](https://github.com/onasunnymorning/domain-os/commit/021ab70d3c4a5c001da5901db1fc1cb0636947af))
* **escrow:** name sanitized derivatives after their suffix and watermark ([1f715f2](https://github.com/onasunnymorning/domain-os/commit/1f715f2878416f293d48063b4b7aa80eb4ad6348))
* **escrow:** overview card at the top of the validation run page ([aca3859](https://github.com/onasunnymorning/domain-os/commit/aca38599221692a531b44d7567796ab9fb278c7a))
* **escrow:** overview card at the top of the validation run page ([b8f386c](https://github.com/onasunnymorning/domain-os/commit/b8f386cecf1136e9d573ecf7168f257f59233724))
* **escrow:** say verification key and receiving identity where an operator reads it ([#429](https://github.com/onasunnymorning/domain-os/issues/429)) ([177e49a](https://github.com/onasunnymorning/domain-os/commit/177e49aa6fe35c3bffdf8c4065239925465d9098))
* **escrow:** tag NNDNs imported from a deposit with reason RDE-import ([0f51e23](https://github.com/onasunnymorning/domain-os/commit/0f51e23c9d648ee1047b1d91da6f98b97d53f972))
* **escrow:** tag NNDNs imported from a deposit with reason RDE-import ([a3cd892](https://github.com/onasunnymorning/domain-os/commit/a3cd89254a36bb93d6a2c19039a72eef7e8af5b3))
* **eve:** accept unsigned .xml and .xml.gz deposits as a distinct profile ([47942b2](https://github.com/onasunnymorning/domain-os/commit/47942b28464f424fb6b275e017c7c0ff7fae7887)), closes [#415](https://github.com/onasunnymorning/domain-os/issues/415)
* **eve:** activities that produce and verify a sanitized derivative ([5343b76](https://github.com/onasunnymorning/domain-os/commit/5343b7661e3012391a58db80e476d73bfef7b52e)), closes [#415](https://github.com/onasunnymorning/domain-os/issues/415)
* **eve:** check referential integrity across a FULL deposit ([a6cc7cc](https://github.com/onasunnymorning/domain-os/commit/a6cc7cc7e89bdf2b25b6e59f7e05ce53f923d4f2))
* **eve:** emit a findings report for every validation run ([a7e2a20](https://github.com/onasunnymorning/domain-os/commit/a7e2a2099980a442c2992fd1d74f4bd7f609bfec))
* **eve:** emit a findings report for every validation run ([b508ba3](https://github.com/onasunnymorning/domain-os/commit/b508ba30b24f4db4a47d7fd7747025d8bb802cf1))
* **eve:** escrow key registry — parties, key versions, arrangements ([#429](https://github.com/onasunnymorning/domain-os/issues/429)) ([06ab9ab](https://github.com/onasunnymorning/domain-os/commit/06ab9ab61d48a1c5a811c05b4851eadf4ebf799e))
* **eve:** escrow key registry — parties, key versions, arrangements ([#429](https://github.com/onasunnymorning/domain-os/issues/429)) ([165ed8f](https://github.com/onasunnymorning/domain-os/commit/165ed8f37d9b786b20548f9f361ce8140282784a))
* **eve:** escrow-sanitize workflow, REST surface and ADR-0008 ([70131fe](https://github.com/onasunnymorning/domain-os/commit/70131feea9c2b6c84a2492898c22c3536062378e)), closes [#415](https://github.com/onasunnymorning/domain-os/issues/415)
* **eve:** immutable record for sanitized derivative runs ([879fb58](https://github.com/onasunnymorning/domain-os/commit/879fb587c01498673a7f357badb409a8a1bcdf7a)), closes [#415](https://github.com/onasunnymorning/domain-os/issues/415)
* **eve:** make the referential-check bound configuration, and size it for .co ([5df9efd](https://github.com/onasunnymorning/domain-os/commit/5df9efd81cff6424ae75f661fedde2384d3d289c))
* **eve:** make the referential-check bound configuration, and size it for .co ([4e8a186](https://github.com/onasunnymorning/domain-os/commit/4e8a186ffb3bfcd9ab47973f038c00a2db0108bd))
* **eve:** record the sanitisation tally, so a quarantined run says how much ([da5ea10](https://github.com/onasunnymorning/domain-os/commit/da5ea10d36d30e96491f044eb6fdd11a397b0d65))
* **eve:** record the sanitisation tally, so a quarantined run says how much ([a3df61a](https://github.com/onasunnymorning/domain-os/commit/a3df61a1732c34deb5b5f6db18a4c6eb3cc552c0))
* **eve:** report contacts and hosts no domain in the deposit uses ([2ad2b67](https://github.com/onasunnymorning/domain-os/commit/2ad2b670e6737b7992c8577741e2855083364aa6))
* **eve:** say which object a finding is about, not just where it is ([fe94bf5](https://github.com/onasunnymorning/domain-os/commit/fe94bf59f0459b002bc2edd050f10af621e6118e))
* **eve:** say which object a finding is about, not just where it is ([943cdfe](https://github.com/onasunnymorning/domain-os/commit/943cdfe6945da77679199678a577083c4d2cd0ea))
* **eve:** say which rule rejected an object, and keep an example of each ([d8948d0](https://github.com/onasunnymorning/domain-os/commit/d8948d0c1cea216f100324325db7c12a673bbc34))
* **eve:** survey the whole source when the profile refuses, and name the gap ([99ea82e](https://github.com/onasunnymorning/domain-os/commit/99ea82e5b2d566bbafcac37ea2cf9cd822d3b5ff))
* **eve:** survey the whole source when the profile refuses, and name the gap ([ccba1fd](https://github.com/onasunnymorning/domain-os/commit/ccba1fd70eeba3451a79dea1dac090d9e21e751d))
* **eve:** token-level RDE sanitizer with a versioned fail-closed profile ([9e9f0dc](https://github.com/onasunnymorning/domain-os/commit/9e9f0dce985c76c1bf109ad963f50f062a65d810)), closes [#415](https://github.com/onasunnymorning/domain-os/issues/415)
* **eve:** validate and create a sanitized XML deposit derivative ([#415](https://github.com/onasunnymorning/domain-os/issues/415)) ([bdcecd5](https://github.com/onasunnymorning/domain-os/commit/bdcecd5fd53f284e465e63ce37bcf7a7a5353a68))
* **eve:** validate signed and encrypted RDE deposits end to end ([#412](https://github.com/onasunnymorning/domain-os/issues/412)) ([5feb288](https://github.com/onasunnymorning/domain-os/commit/5feb2880a7323820be38987b6572c68ced1b12d1))
* **eve:** validate signed and encrypted RDE deposits end to end ([#412](https://github.com/onasunnymorning/domain-os/issues/412)) ([1062122](https://github.com/onasunnymorning/domain-os/commit/1062122471c65754a8cf89595c9300c9d282083f))
* **jisc:** gate the direct import on a pure-read QA report before any Postgres write ([907d2cf](https://github.com/onasunnymorning/domain-os/commit/907d2cf5165a5323d314e91e0115db42abd4ec0f))
* make cross-TLD contamination structurally impossible ([#415](https://github.com/onasunnymorning/domain-os/issues/415)) ([37c11fc](https://github.com/onasunnymorning/domain-os/commit/37c11fc6eaf6e2ba0e72d16d5e10a4865842aa99))
* **repo:** guard domain, NNDN and phase updates with their TLD ([#415](https://github.com/onasunnymorning/domain-os/issues/415)) ([01c1830](https://github.com/onasunnymorning/domain-os/commit/01c183009cc23b84cb22bd7a97695026fe56f9fd))
* **tenancy:** typed tenant scopes and one derivation point (INV-02) ([b0d6e0b](https://github.com/onasunnymorning/domain-os/commit/b0d6e0b7c70721a3fb9a68da350153f4a7ad9971))
* **ui:** capture launch input for the two escrow workflows ([beed141](https://github.com/onasunnymorning/domain-os/commit/beed141b4634cc51e015721a48b325aea6c4550c))
* **ui:** draw the escrow deposit instead of describing it ([#429](https://github.com/onasunnymorning/domain-os/issues/429)) ([4815ac9](https://github.com/onasunnymorning/domain-os/commit/4815ac9c4cf81e14031d517da6e7196ba4d576cb))
* **ui:** escrow configuration in the direction deposits travel ([#429](https://github.com/onasunnymorning/domain-os/issues/429)) ([93c4978](https://github.com/onasunnymorning/domain-os/commit/93c497885ee2d79b9196e7627881452f2a90d9d5))
* **ui:** make the profile element visible in every auth state ([fee23c4](https://github.com/onasunnymorning/domain-os/commit/fee23c4eb08d55c66cb9cb8b3931ad3c635fe7d5))
* **ui:** make the profile element visible in every auth state ([38fa6fc](https://github.com/onasunnymorning/domain-os/commit/38fa6fc6a5fa8e7395852711d73d1102cdc6ac78))
* **ui:** say who sends escrow deposits, and whether it works ([#429](https://github.com/onasunnymorning/domain-os/issues/429)) ([65f21e5](https://github.com/onasunnymorning/domain-os/commit/65f21e5e9e4c68d815e5c30927aa535653e5b735))


### Bug Fixes

* **deps:** bump golang.org/x/text to v0.39.0 for CVE-2026-56852 ([e2b0889](https://github.com/onasunnymorning/domain-os/commit/e2b08891377e46df70a25af55f14e3d120885e80))
* **deps:** clear the Trivy HIGH failing the image builds ([809383f](https://github.com/onasunnymorning/domain-os/commit/809383f78f17e9ee4857d6eea35031752e5fdf97))
* **entities:** keep "." out of generated authInfo so NewContact cannot reject it ([b2194d9](https://github.com/onasunnymorning/domain-os/commit/b2194d966eaf03af0e8b0a26b82c4b6a406a556b))
* **escrow:** generate a random authInfo on import instead of stamping a shared constant ([8dd39c2](https://github.com/onasunnymorning/domain-os/commit/8dd39c225225453eb52247059f30670a467b5fce))
* **escrow:** generate a random authInfo on import instead of stamping a shared constant ([6015e6d](https://github.com/onasunnymorning/domain-os/commit/6015e6db59b230c5a06370190e5e60f2998fde6f))
* **escrow:** record dropped import failures and guard Import from the workers ([bd5dc85](https://github.com/onasunnymorning/domain-os/commit/bd5dc85bef428589937a817dbea911f168491751)), closes [#411](https://github.com/onasunnymorning/domain-os/issues/411)
* **escrow:** reopen a sanitization run that ended in ERROR instead of replaying it ([db5d799](https://github.com/onasunnymorning/domain-os/commit/db5d79976f09ff245df029efd60cc682673f6386))
* **escrow:** reopen a sanitization run that ended in ERROR instead of replaying it ([#415](https://github.com/onasunnymorning/domain-os/issues/415)) ([e1abd0e](https://github.com/onasunnymorning/domain-os/commit/e1abd0e34fb12ce821b9fb0e669ed0da2d330e79))
* **escrow:** stop an import re-tagging another TLD's domains ([6e541c3](https://github.com/onasunnymorning/domain-os/commit/6e541c337adfc4c36df5ac7bd3037e3066808b32))
* **escrow:** stop an import re-tagging another TLD's domains, and stop sanitize replaying a different suffix ([#415](https://github.com/onasunnymorning/domain-os/issues/415)) ([f0e8fa6](https://github.com/onasunnymorning/domain-os/commit/f0e8fa674efe9609f2e88b6fb9892de04b0a459c))
* **eve:** a reference the deposit does not carry is an ERROR ([59d9d70](https://github.com/onasunnymorning/domain-os/commit/59d9d70b0f1267a9e98945c4a60568d7d543d35a))
* **eve:** accept a registry key whose subkeys cannot be read ([#429](https://github.com/onasunnymorning/domain-os/issues/429)) ([6523621](https://github.com/onasunnymorning/domain-os/commit/6523621549b9ecef162f36d0db602f12f94ae428))
* **eve:** accept a registry key whose subkeys cannot be read ([#429](https://github.com/onasunnymorning/domain-os/issues/429)) ([9fabcf6](https://github.com/onasunnymorning/domain-os/commit/9fabcf6a45ef680255c0e3f89423b14d627ac214))
* **eve:** judge a deposit by RFC 9022, and say which rule rejected an object ([7ac85b8](https://github.com/onasunnymorning/domain-os/commit/7ac85b8f87cb94e65ba68778f65b53be00a85cef))
* **eve:** judge a deposit by RFC 9022, not by this registry's conventions ([050df4a](https://github.com/onasunnymorning/domain-os/commit/050df4a6c197f759b6b38378ec99485e082f3de9))
* **eve:** let the escrow key registry work with Auth0 disabled ([#429](https://github.com/onasunnymorning/domain-os/issues/429)) ([90b6187](https://github.com/onasunnymorning/domain-os/commit/90b618730e3fa4b2158d6d26d5deea6967d37035))
* **eve:** let the escrow key registry work with Auth0 disabled ([#429](https://github.com/onasunnymorning/domain-os/issues/429)) ([702d53d](https://github.com/onasunnymorning/domain-os/commit/702d53d8bcba4df210f7f910a1877e10a0bc4967))
* **eve:** never drop a subkey that could sign, and say which key signed ([#429](https://github.com/onasunnymorning/domain-os/issues/429)) ([98264b8](https://github.com/onasunnymorning/domain-os/commit/98264b878381fd7cabcc1e5df7abd623fbe7a312))
* **eve:** never drop a subkey that could sign, and say which key signed ([#429](https://github.com/onasunnymorning/domain-os/issues/429)) ([195b117](https://github.com/onasunnymorning/domain-os/commit/195b117c984347fd59d209ec5fa55de8fa4853e2))
* **eve:** put the sanitisation staging object where a lifecycle rule can reach it ([cc425e6](https://github.com/onasunnymorning/domain-os/commit/cc425e6c7a505c8fd12eaf5912ab75c2a03a3abc))
* **eve:** put the sanitisation staging object where a lifecycle rule can reach it ([ce3606e](https://github.com/onasunnymorning/domain-os/commit/ce3606e73ed569e910c5556220c5505c2c04f445))
* **eve:** register escrow activities without a decryption keyring ([1f9421c](https://github.com/onasunnymorning/domain-os/commit/1f9421c06234a53b77f708e6d220ed1e7a7f6b85))
* **eve:** register escrow activities without a decryption keyring ([970346c](https://github.com/onasunnymorning/domain-os/commit/970346c2fd69c2bc2c13082c1dd31441b9b70b83))
* **eve:** say why a registry key was refused, and keep the paste ([#429](https://github.com/onasunnymorning/domain-os/issues/429)) ([5c734ea](https://github.com/onasunnymorning/domain-os/commit/5c734eaa31b8bdf27b785418727ac4f6c04f8297))
* **eve:** say why a registry key was refused, and keep the paste ([#429](https://github.com/onasunnymorning/domain-os/issues/429)) ([491f4a2](https://github.com/onasunnymorning/domain-os/commit/491f4a2869546a860294ec686274152066300db3))
* **eve:** stop one registrar's URL from killing a 12-million-object validation ([ef2f9ba](https://github.com/onasunnymorning/domain-os/commit/ef2f9ba34d8c0645e32cbd81b45576b57988059b))
* **eve:** stop one registrar's URL from killing a 12-million-object validation ([cab0b09](https://github.com/onasunnymorning/domain-os/commit/cab0b09a1b636cd03a6f6448ff3bdefa0b679c19))
* **frontend:** clear new npm audit findings failing frontend-tests ([00c91ac](https://github.com/onasunnymorning/domain-os/commit/00c91ace46f634266d79332a0fef92adc5369db8))
* **frontend:** resolve npm audit high-severity vulnerabilities ([a4c9cdc](https://github.com/onasunnymorning/domain-os/commit/a4c9cdcae1f2d4bcc9640b7fb95824d79cc9acc6))
* **jisc:** stop ImportToAdminAPI stamping a shared authInfo, and publish the QA report under its standard name ([db9d8c4](https://github.com/onasunnymorning/domain-os/commit/db9d8c4de05aa3ffeda923d9fb83b2c240061dfa))
* **lint:** annotate the domains_within_tld sample query for gosec G202 ([44b7f9f](https://github.com/onasunnymorning/domain-os/commit/44b7f9fddde8d98d8542d048c2692c5ba5e3b52b))
* **lint:** clear errcheck (165 -&gt; 0) ([4d15a0c](https://github.com/onasunnymorning/domain-os/commit/4d15a0c34ead5b236ebccd7cac0f7e3b8fda3b76)), closes [#411](https://github.com/onasunnymorning/domain-os/issues/411)
* **lint:** clear gocritic (77 -&gt; 0) ([7f19708](https://github.com/onasunnymorning/domain-os/commit/7f19708c5d35366e7894f674296e7e53143ba05d)), closes [#411](https://github.com/onasunnymorning/domain-os/issues/411)
* **lint:** clear gosec (150 -&gt; 0) ([d5eae72](https://github.com/onasunnymorning/domain-os/commit/d5eae724565ca871183ffd562e48ff995399b654)), closes [#411](https://github.com/onasunnymorning/domain-os/issues/411)
* **lint:** clear ineffassign and unused (20 findings) ([07b8252](https://github.com/onasunnymorning/domain-os/commit/07b82526d5ee08e76c091629d7074d87b4bfbe13))
* **lint:** clear staticcheck (83 -&gt; 0) ([36a4b26](https://github.com/onasunnymorning/domain-os/commit/36a4b262c91cf281fd66dec43c95a214220a3b0b)), closes [#411](https://github.com/onasunnymorning/domain-os/issues/411)
* **security:** clear high-severity findings blocking CI (npm audit + Trivy) ([0dccd6d](https://github.com/onasunnymorning/domain-os/commit/0dccd6d59414984245a36eb3d9f2a77b440ca164))
* **security:** clear the npm audit and Trivy findings failing ci-security ([f374500](https://github.com/onasunnymorning/domain-os/commit/f374500b9379a0dae981a608b34088a5d6ac7bf8))
* **Tiltfile:** update version retrieval to use git tags instead of VERSION file ([ad0dd5a](https://github.com/onasunnymorning/domain-os/commit/ad0dd5a3715747321194c64bfaaf166e5fc276db))
* **tlds:** rank accredited registrars by TLD-scoped DUMs, not one page of them ([621a113](https://github.com/onasunnymorning/domain-os/commit/621a1138ed1d5e31aadb7be2659be09d2a6e6b93))
* **tlds:** rank accredited registrars by TLD-scoped DUMs, not one page of them ([b4b40db](https://github.com/onasunnymorning/domain-os/commit/b4b40dbaa16ca1d4c4fe54bf22013516e6bbd550))
* **ui:** capture launch input for the two escrow workflows ([65cc7e9](https://github.com/onasunnymorning/domain-os/commit/65cc7e9dfe7ca97e6e74198aface93c4018f20b6))
* **ui:** open the workflow window on the workflow that was just launched ([7b20efb](https://github.com/onasunnymorning/domain-os/commit/7b20efba215b5694a7054b7171b9b8f792ed18c7))
* **ui:** open the workflow window on the workflow that was just launched ([f112ebc](https://github.com/onasunnymorning/domain-os/commit/f112ebc55977054015ae4b1c61a5531eccbb9142))

## [0.8.4](https://github.com/onasunnymorning/domain-os/compare/v0.8.3...v0.8.4) (2026-07-23)


### Bug Fixes

* **deps:** bump grpc to v1.82.1 to clear Trivy HIGH finding ([0fa9ddb](https://github.com/onasunnymorning/domain-os/commit/0fa9ddb7d0b34f168c47ee30e8361eac5d17a0b8))
* **escrow:** heartbeat every staging import phase ([727ffe3](https://github.com/onasunnymorning/domain-os/commit/727ffe3a9bf07058b835178c1b60a0b1b42bf304))
* **escrow:** heartbeat every staging import phase ([93af07b](https://github.com/onasunnymorning/domain-os/commit/93af07b9937631e079c719454614ba45080fdf94))
* **frontend:** hoist postcss override to clear high-severity advisory ([1434776](https://github.com/onasunnymorning/domain-os/commit/14347763425e50dee91b8fb5a0822d7d2a55a567))
* **frontend:** override sharp to 0.35.x to clear npm audit gate ([099485c](https://github.com/onasunnymorning/domain-os/commit/099485ce5e160655873b842ef068aae8a1f1817c))
* **frontend:** regenerate lockfile with npm 10 to match CI ([083e9f0](https://github.com/onasunnymorning/domain-os/commit/083e9f01a7dff35917f340217f63f2c3d38b6a19))
* stop redundant registrar sync events and log bulk-created ClIDs ([f957633](https://github.com/onasunnymorning/domain-os/commit/f95763324c4e4da8b3f4d2283d559992b807bb19))
* stop redundant registrar sync events and log bulk-created ClIDs ([e51a2e2](https://github.com/onasunnymorning/domain-os/commit/e51a2e2e79000aceb817cd4cc2fcbe8aa0fbb32a))

## [0.8.3](https://github.com/onasunnymorning/domain-os/compare/v0.8.2...v0.8.3) (2026-07-16)


### Bug Fixes

* harden DB credential handling, surface auth failures, and clean up deploy contract ([19e603d](https://github.com/onasunnymorning/domain-os/commit/19e603d9e006263dffad77d54db0696ae1700226))

## [0.8.2](https://github.com/onasunnymorning/domain-os/compare/v0.8.1...v0.8.2) (2026-07-11)


### Bug Fixes

* **db:** escape credentials when building the postgres DSN ([3f6ec93](https://github.com/onasunnymorning/domain-os/commit/3f6ec93798c4858a11e35488278260f5929e2da2))

## [0.8.1](https://github.com/onasunnymorning/domain-os/compare/v0.8.0...v0.8.1) (2026-07-11)


### Performance Improvements

* **ci:** cross-compile Go images for arm64 and drop BUILD_DATE ([25a014b](https://github.com/onasunnymorning/domain-os/commit/25a014b2e209afe70b7785c309dcd1d430f75a4f))
* **ci:** cross-compile Go images for arm64 and drop BUILD_DATE ([09ce22f](https://github.com/onasunnymorning/domain-os/commit/09ce22f4d8c63477e83efe9337796a8f4cd271f6))

## 0.8.0 (2026-07-11)


### Features

* 197 improve logging middleware ([e6cd926](https://github.com/onasunnymorning/domain-os/commit/e6cd9269430b3c2ba6d8cf67507b4de601e19840))
* add --streaming option to escrow cli tool driven by the StreamingEscrowService ([b9b2808](https://github.com/onasunnymorning/domain-os/commit/b9b28083a137a29421cf8ce499b832ff48be414d))
* add AcceptDate to DomainTransfer and enhance approval logic with tests ([ee1ad92](https://github.com/onasunnymorning/domain-os/commit/ee1ad925a6415eae34199fc629213b29f0ca7bbc))
* add Accordion and Switch components with animations and styling, and update dependencies ([45f7411](https://github.com/onasunnymorning/domain-os/commit/45f7411dd3fb7a42276a40a3903c1c08f9583992))
* add AllowEscrowImport and EnableDNS fields to TLD, implement SetAllowEscrowImport method, and enhance error handling in TLDService ([a7a0084](https://github.com/onasunnymorning/domain-os/commit/a7a0084f5657c69a1c9baf852f5bf58b462547e3))
* add BulkCreate method to ContactService for batch contact creation ([a5e3e00](https://github.com/onasunnymorning/domain-os/commit/a5e3e006b573a52b4f89ddbca5d137e5ab9cc75b))
* add BulkCreate method to DomainService and DomainRepository for bulk domain creation + expose in DomainController as endpoint ([0f91ca8](https://github.com/onasunnymorning/domain-os/commit/0f91ca8e71b43f06c35918c1cdcc311eaa110669))
* add BulkCreate method to HostRepository Interface ([acabd5b](https://github.com/onasunnymorning/domain-os/commit/acabd5bf91a40fc22f13ebb7adecace3199b4043))
* add BulkCreate method to HostService and HostRepository for creating multiple hosts in a single transaction ([5f6e615](https://github.com/onasunnymorning/domain-os/commit/5f6e6155c9a346f4c0e73d49f0dbf528cdf07c68))
* add BulkCreateContacts endpoint to ContactController and implement BulkCreate method in ContactService ([bd1645f](https://github.com/onasunnymorning/domain-os/commit/bd1645f378aeae86fe5c68f90eb92bca044d8ff0))
* add changelog template and configuration for version tracking ([69b6552](https://github.com/onasunnymorning/domain-os/commit/69b655274e1e25e264e5ce6dceae0e9ce021b056))
* Add Clone method to Host and Domain entities for deep copying functionality include zap.logger DomainLifecycleEvents on relevant DomainService functions ([031d465](https://github.com/onasunnymorning/domain-os/commit/031d465e49b4e56caa36a8c811b4ece1fda710bb))
* add Cloud infrastructure page with service links ([d04a432](https://github.com/onasunnymorning/domain-os/commit/d04a432574cf5e89450d8b5b84b90f074e138b1d))
* add CoLogo component and implement a toggleable logo switcher in the Sidebar ([7eb1742](https://github.com/onasunnymorning/domain-os/commit/7eb1742dcd8f59d8b3c62ad9d0a833f9ff76d346))
* add comprehensive EPP server update summary including library migration, rate limiting, Docker containerization, and testing infrastructure ([e36d9f6](https://github.com/onasunnymorning/domain-os/commit/e36d9f612060a04d81d50e6ce23fad380ab2d883))
* add configurable log level for EPP server and update documentation ([8ea5787](https://github.com/onasunnymorning/domain-os/commit/8ea578731844f9f88d18a2f108103df03d92fca0))
* Add correlation ID handling to workflows and activities + lifecycle cli ([410a8eb](https://github.com/onasunnymorning/domain-os/commit/410a8ebd663e19344bf2a5175bdac834d3866798))
* add Count endpoint to NNDNController with filtering options ([930404f](https://github.com/onasunnymorning/domain-os/commit/930404f12b316a9801b0b2436d1ad8ff1ce2c8e6))
* add Count method to GormNNDNRepository for counting NNDNs with filters ([52c947d](https://github.com/onasunnymorning/domain-os/commit/52c947d249fb7a4c4bf7ce460463ac82ee29418f))
* add Count method to NNDNService and NNDNRepository for counting NNDNs with optional filters ([65501d7](https://github.com/onasunnymorning/domain-os/commit/65501d78b00b6ec78f9e7e02abf7b553aa2d30a7))
* add Count method to RegistryOperatorRepository for counting with filters ([be6bb0f](https://github.com/onasunnymorning/domain-os/commit/be6bb0fb35528dc94edfb9809e8cd3243f547c0d))
* Add create and update registrar functionality with form validation ([3cfef60](https://github.com/onasunnymorning/domain-os/commit/3cfef6072804d3865c2071562a62afdfd9ad557b))
* add CreateRegistrar activity and update SyncRegistrarsWorkflow to handle reserved registrars ([5cc1afa](https://github.com/onasunnymorning/domain-os/commit/5cc1afa134329e4af2d62493e05ccbb9d307fea9))
* add CSV export functionality and improve filter UI across TLDs and Registrar pages ([e909f47](https://github.com/onasunnymorning/domain-os/commit/e909f478e56e3a98c9792a6fac16e68a97d5d635))
* add csv-to-sqlite subcommand to escrow cli to build a queryable sqllite database from the csv files produced by the analysis command ([b9b2808](https://github.com/onasunnymorning/domain-os/commit/b9b28083a137a29421cf8ce499b832ff48be414d))
* Add DNS lookup modal and domain status widget, and enhance domain lifecycle display. ([46c6847](https://github.com/onasunnymorning/domain-os/commit/46c684782e083856840a6dabd365f9320086294b))
* Add domain count display to TLDs page with async loading ([8a1db5e](https://github.com/onasunnymorning/domain-os/commit/8a1db5ece39a71f0eb92067d7b31b3de276fd312))
* add domain management hooks, TLD widgets, and UI components for domain quotes and registrar statistics. ([0b113d1](https://github.com/onasunnymorning/domain-os/commit/0b113d1c400b9093b9b31eeb19d6530d250a4309))
* Add DomainLifecycleWidget to visualize domain registration and grace periods, introducing a new Progress UI component. ([f66f392](https://github.com/onasunnymorning/domain-os/commit/f66f3922d3c62ad91cbf7db1a46245ca91883709))
* add domains management page with filtering and pagination ([d6a6ab1](https://github.com/onasunnymorning/domain-os/commit/d6a6ab1589e791ea281c34dd1a69f60c26e85a7c))
* add dynamic resource links and environment variables for external tools ([e08c24e](https://github.com/onasunnymorning/domain-os/commit/e08c24e80d9126bf80222ff840c13d95baa2612f))
* add email field to CreateRegistrarCommand and update related test assertions ([6db5099](https://github.com/onasunnymorning/domain-os/commit/6db509971cb630dc3cad9cc3062729fe1c474bf4))
* add environment variables reference to Cloud page ([5e29e91](https://github.com/onasunnymorning/domain-os/commit/5e29e9110be8a01ad3a7e8fc6bbf3592b939ae19))
* Add Escrow Import functionality with UI updates and backend support ([11aa993](https://github.com/onasunnymorning/domain-os/commit/11aa9930d4c0751e9ef2f22190d781e47601e1d6))
* Add Escrow Imports functionality and UI integration ([22fd940](https://github.com/onasunnymorning/domain-os/commit/22fd9408d7ac5ac58263400f859fab7d9fecf92f))
* add favicon and Alpaca logo, enhance TLD details with active phases ([2bd5e10](https://github.com/onasunnymorning/domain-os/commit/2bd5e10455f5c99b2e0b89735e45a7ea8790f138))
* add filtering capabilities to ListRegistryOperators endpoint ([f4a0814](https://github.com/onasunnymorning/domain-os/commit/f4a08144d9274119213feaf70ae27f384a941a82))
* add filtering options to ListHosts endpoint ([16ac0cd](https://github.com/onasunnymorning/domain-os/commit/16ac0cd0c72bb835089affd6d75ff1ae6bf3194f))
* add ForceRenew method to domain service and controller for unconditional domain renewal ([4848fe9](https://github.com/onasunnymorning/domain-os/commit/4848fe931fb9fdeb0ce5c48dddc4d5515b479675))
* add frontend and registry-operators/count ([08721c9](https://github.com/onasunnymorning/domain-os/commit/08721c967540896dbb587766e557685420a7e43e))
* add GetRegistrarListItems activity and update workflows to use bearer token for API requests ([946a2ae](https://github.com/onasunnymorning/domain-os/commit/946a2aed55a01e1aca06c3667869f26983a4f500))
* add gitleaks scanning job to CI workflow for secret detection ([3cd35eb](https://github.com/onasunnymorning/domain-os/commit/3cd35eb776155c5ff74eb8c703e367881de9eec5))
* add Helm charts for Metabase and Traefik with necessary configurations and resources ([c4928d8](https://github.com/onasunnymorning/domain-os/commit/c4928d896c06c709712899cca9251570200f29a5))
* add Helm charts for various services and remove deprecated files ([0933709](https://github.com/onasunnymorning/domain-os/commit/093370960987cc60272ec705ecf7e2a14d16edcd))
* add hourly synchronization schedule for registrars and update related workflows ([5ebad4d](https://github.com/onasunnymorning/domain-os/commit/5ebad4debb8505f351452a44ebfbb570d3557ab1))
* add IANARegistrarStatusUnknown and validation method, update registrar struct and tests to inclue IANAStatus ([7259661](https://github.com/onasunnymorning/domain-os/commit/72596619ba949876f8320b56d94737a1edf8bf77))
* add ID field to PremiumLabel entity and update related methods for consistency ([d84e783](https://github.com/onasunnymorning/domain-os/commit/d84e7832f0790d3a07e570082ae3ccecb2a640a4))
* add indexing to DropCatch, RenewedYears, and AuthInfo fields in Domain and TLD structs ([28b95ca](https://github.com/onasunnymorning/domain-os/commit/28b95ca230bfa6355dcada6485733f65a6d06dcb))
* add initial data files and implement ICANN registrar CSV handling ([c5dcb7c](https://github.com/onasunnymorning/domain-os/commit/c5dcb7c6a915f6dbec6126d9d460aa8d30cfc6ba))
* Add IsRegistrarAccreditedForTLD method and response structure for accreditation checks ([399e2b2](https://github.com/onasunnymorning/domain-os/commit/399e2b2c730ed2ed7ae87b6da1a65f57023b9379))
* Add IsRegistrarAccreditedForTLD method, check in Register endpoint and expose as endpoint ([172aeda](https://github.com/onasunnymorning/domain-os/commit/172aeda0aae34bb13de33bbbdf604344d3dedcfc))
* add labels to Kubernetes resources and clean up unused configurations ([acad336](https://github.com/onasunnymorning/domain-os/commit/acad33658358b612c0d07af9bdf8ea6ab080dac0))
* add lifecycle event logging for domain operations and introduce TransactionTypeUpdate ([0045221](https://github.com/onasunnymorning/domain-os/commit/0045221052f24fb3fab5addd01550cfb08fa39f8))
* add ListContactsFilter for query parameter construction and implement tests ([21d4a92](https://github.com/onasunnymorning/domain-os/commit/21d4a921cdde22e0263ccf91b63590cafdb71f74))
* add ListHostsFilter for query parameter construction and implement tests ([dbc5188](https://github.com/onasunnymorning/domain-os/commit/dbc518877d5b7c4cad02fc4003dae18db751d74c))
* add ListPremiumLabelsFilter and ListPremiumListsFilter with ToQueryParams method for query string conversion ([c4c3586](https://github.com/onasunnymorning/domain-os/commit/c4c3586d010de5a630dfd8e04ec37c710cfd53d1))
* Add ListRestoredDomains and CountRestoredDomains methods to DomainRepository ([d123d34](https://github.com/onasunnymorning/domain-os/commit/d123d34e39c3893fdd77f2431d8d783686030429))
* Add ListRestoredDomains and CountRestoredDomains methods to DomainRepository Interface ([e76a6ad](https://github.com/onasunnymorning/domain-os/commit/e76a6ad38a3cc3f11559fe548fb8400bbc895d60))
* Add ListRestoredDomains and CountRestoredDomains methods to DomainService and DomainRepository ([3353f6e](https://github.com/onasunnymorning/domain-os/commit/3353f6e219076bf9e658ac020a063fbe9864f148))
* add ListSpec5LabelsFilter struct and corresponding ToQueryParams method with tests ([a108ab6](https://github.com/onasunnymorning/domain-os/commit/a108ab60a2a7d9fa6672768d21b84a158c2a1bba))
* add MIT License and enhance README with context on system requirements ([e73cf24](https://github.com/onasunnymorning/domain-os/commit/e73cf244f922abece6701dc066e1f19a18038f08))
* add ON CONFLICT DO NOTHING to BulkCreate to prevent batch failures on name collisions ([0f37d70](https://github.com/onasunnymorning/domain-os/commit/0f37d7065f2827098c18467991415809ba45e78f))
* Add phases API for managing TLD phases including listing, creating, and deleting phases ([fa4cb10](https://github.com/onasunnymorning/domain-os/commit/fa4cb100b923e9fd58cbc00fd5bc3778b41fd09d))
* add PrettyXMLLogger for formatted XML output and enhance greeting display ([fe05001](https://github.com/onasunnymorning/domain-os/commit/fe05001e75229b4cb1a4fca728021b9e9fc90cc6))
* Add PurgeDomain method to DomainService and implement domain purging logic + expose endpoint - working postman tests ([579a9d8](https://github.com/onasunnymorning/domain-os/commit/579a9d89b87797969547534b34075d9834ce7aa7))
* Add quote retrieval functionality to domain check and lifecycle events ([b85a521](https://github.com/onasunnymorning/domain-os/commit/b85a5210b387ea22b74670687a8e38faf4b118f2))
* Add reasoning validation and new run management features ([6d6fd6d](https://github.com/onasunnymorning/domain-os/commit/6d6fd6d86bd05834cecfb7e6f8bf40a05cbc1c54))
* Add Registrar Management page with IANA and System Registrars tabs ([8aaf354](https://github.com/onasunnymorning/domain-os/commit/8aaf35429eb6baa4ebf224e4059f94a9ac9d5348))
* add registrar synchronization workflow and related activities for IANA registrars ([8191484](https://github.com/onasunnymorning/domain-os/commit/819148425932b8e3d3df4ecb22bfc3f4c7c76291))
* add RegistrarLifecycleEvent entity for event tracking and correlation ([fb60852](https://github.com/onasunnymorning/domain-os/commit/fb608526150c99aeb54a42aad25bbbd3c122cb43))
* add render.yaml Blueprint for TEST env ([4926df5](https://github.com/onasunnymorning/domain-os/commit/4926df56531bf265b59af563910e26b67355998e))
* Add RestoreWorkflow and ListRestoredDomains and RenewDomain activity ([6290590](https://github.com/onasunnymorning/domain-os/commit/62905904621c3a205fc2f0dbeaa62cfa2e316766))
* add retagging step for sync worker in GitHub Actions workflow ([21c489e](https://github.com/onasunnymorning/domain-os/commit/21c489e45b25b715752fab27af6e4d1a44bffbee))
* add SetDomainStatus and UnSetDomainStatus activities with corresponding tests ([383c326](https://github.com/onasunnymorning/domain-os/commit/383c326951d3d423f7e89d52b93756966caacca9))
* add SetStatus and UnSetStatus methods to DomainService for managing domain statuses ([ee50d4f](https://github.com/onasunnymorning/domain-os/commit/ee50d4f46663414989eb7ebb94ba0932a1752f5c))
* add SetTLDStatus and DeleteTLDStatus methods to TLDController for managing AllowEscrowImport status ([c0a7cd2](https://github.com/onasunnymorning/domain-os/commit/c0a7cd250b45d7d3b9d821361ab29129288f4311))
* Add Suspense for lazy loading in Domains and TLDs pages; update ESLint config and domain types for stricter type checks ([35d9ee5](https://github.com/onasunnymorning/domain-os/commit/35d9ee5c1d25f7edc2948c04cd6981dd16fd546d))
* add Temporal stack and domain lifecycle worker to Docker configurations; enhance IANA registrars handling in activities and tests ([ff18504](https://github.com/onasunnymorning/domain-os/commit/ff18504f6a94676df54e7016f6fa2b6c154cdf4c))
* add Temporal UI link to registrar sync workflow response and update docker-compose for UI URL ([601ba1c](https://github.com/onasunnymorning/domain-os/commit/601ba1c56034c94d6f0baef42e95aa9047fe9c03))
* add testing setup with Vitest and Testing Library ([10d8f2a](https://github.com/onasunnymorning/domain-os/commit/10d8f2a8b59bec7da2c6a2c6cf4e13e768459a37))
* add tests for filter extraction from context in premium and NNDN controllers ([6d59ca5](https://github.com/onasunnymorning/domain-os/commit/6d59ca536d859ff4892ed838775db51550658cea))
* Add TLDBadges component to display TLDs associated with a registry ID ([fa4cb10](https://github.com/onasunnymorning/domain-os/commit/fa4cb100b923e9fd58cbc00fd5bc3778b41fd09d))
* add TLDs field to RegistryOperator and RyID field to TLD entity ([696688b](https://github.com/onasunnymorning/domain-os/commit/696688bcf5cd838fe4f5130ee6a5f26da2d8f394))
* add ToQueryParams method to ListRegistrarsFilter for converting filters to query string ([9a7f00c](https://github.com/onasunnymorning/domain-os/commit/9a7f00c062b179facb6e986011c8d881f8ddf32a))
* add unified worker deployment for TEST ([269f32a](https://github.com/onasunnymorning/domain-os/commit/269f32aa5b4de3b8aa6904c8f493f7179fe87d17))
* Add utility functions for date formatting and phase status checks ([fa4cb10](https://github.com/onasunnymorning/domain-os/commit/fa4cb100b923e9fd58cbc00fd5bc3778b41fd09d))
* Add validation error for invalid domain label in phase and refactor domain check functionality ([7914653](https://github.com/onasunnymorning/domain-os/commit/7914653f0d6f21bc02f5959d9edf47ce8666fb0d))
* aedit json tags on ListItemResult ([e655800](https://github.com/onasunnymorning/domain-os/commit/e6558006cd818f0c0b54815f380ee50f08598d93))
* align frontend phase overlap validation with backend semantics and improve user feedback ([b3671eb](https://github.com/onasunnymorning/domain-os/commit/b3671ebb329e650ef4d21a157f2929d3f91fde79))
* Configure CORS for local development and set frontend API environment variables in Tiltfile. ([a13abd7](https://github.com/onasunnymorning/domain-os/commit/a13abd76711a20f6119db02de0be1974d3d09406))
* consolidate shell scripts into a comprehensive Makefile for improved maintainability and command discoverability ([b62402c](https://github.com/onasunnymorning/domain-os/commit/b62402c0e4bdd939ec2e4426a9762ab42688c0fc))
* convert csv analysis to sqlite ([cc970f5](https://github.com/onasunnymorning/domain-os/commit/cc970f5d3a98e1d1f0bfda1d17fed4c3c3a9bbce))
* Create a reusable Calendar component with custom styling and functionality ([fa4cb10](https://github.com/onasunnymorning/domain-os/commit/fa4cb100b923e9fd58cbc00fd5bc3778b41fd09d))
* Create RadioGroup component for selecting options with custom styling ([fa4cb10](https://github.com/onasunnymorning/domain-os/commit/fa4cb100b923e9fd58cbc00fd5bc3778b41fd09d))
* Define phase types and structures in TypeScript for better type safety ([fa4cb10](https://github.com/onasunnymorning/domain-os/commit/fa4cb100b923e9fd58cbc00fd5bc3778b41fd09d))
* Develop Checkbox component using Radix UI for better accessibility ([fa4cb10](https://github.com/onasunnymorning/domain-os/commit/fa4cb100b923e9fd58cbc00fd5bc3778b41fd09d))
* Develop Sheet component for sliding panels with customizable content ([fa4cb10](https://github.com/onasunnymorning/domain-os/commit/fa4cb100b923e9fd58cbc00fd5bc3778b41fd09d))
* enable heartbeat-based liveness for escrow import activities ([9071418](https://github.com/onasunnymorning/domain-os/commit/9071418db6fd399369498d2fde67eafadc29c862))
* enhance CreateRegistrarCommand from IANARegistrar with GurID and RdapBaseURL, add validation for GurID, and update tests ([b63d20d](https://github.com/onasunnymorning/domain-os/commit/b63d20dd42dc82d9e34b01d6922ef8848d6355ff))
* enhance dashboard with event tracking, reorganize workflow UI, and refactor domain services and infrastructure components ([277a5f5](https://github.com/onasunnymorning/domain-os/commit/277a5f579c8252287ecebd7e12a5a270d58e6975))
* enhance domain detail page with formatted date displays and links for TLDs and registrars ([05e0d3b](https://github.com/onasunnymorning/domain-os/commit/05e0d3b861acbc80eac5efef01c31137dec4603e))
* Enhance domain lifecycle event logging with correlation ID and price points ([97ddca2](https://github.com/onasunnymorning/domain-os/commit/97ddca2349b497c5c7edb06fc7febbc284fd101d))
* enhance domain lifecycle management with restore schedule and activity updates ([ef99aa3](https://github.com/onasunnymorning/domain-os/commit/ef99aa3354aa339f6bc897b4669ec0c54966a5f5))
* enhance domain transfer functionality with comprehensive checks and new transfer management ([10e1274](https://github.com/onasunnymorning/domain-os/commit/10e127468bff90b94dbbfbbf2ca80c8f43a4f075))
* Enhance escrow import workflow with out-of-band event storage and improved error handling ([3f999ad](https://github.com/onasunnymorning/domain-os/commit/3f999ad12ba2ef6ccd52f8041b07ae0098b433aa))
* enhance GATimeline and PhaseCard components with improved padding and shadow effects for better visual clarity ([5deed39](https://github.com/onasunnymorning/domain-os/commit/5deed393841a16ec1e5bbe6af4b4bb2f0f40a245))
* enhance home page with domain count and create links for domains, TLDs, and registrars ([84731c7](https://github.com/onasunnymorning/domain-os/commit/84731c73138c8167c5da271e1d9919c381360484))
* enhance IANA status display in registrar detail page ([05c6da3](https://github.com/onasunnymorning/domain-os/commit/05c6da3e70bf6100f3f3520a09e5c8bd2463f263))
* Enhance import functionality by adding domain and host status mapping from SQLite ([87d5ae9](https://github.com/onasunnymorning/domain-os/commit/87d5ae9d3a44517cac2000dbc2f9ab0faacec5b2))
* enhance ListContacts method with filtering options and add corresponding tests ([ecef7a7](https://github.com/onasunnymorning/domain-os/commit/ecef7a74cb034ce1ed8dd28b72184631357a6f8d))
* enhance MOSAPI client with measurement details retrieval and logging; add new endpoint for available measurement IDs ([e5a8c39](https://github.com/onasunnymorning/domain-os/commit/e5a8c39260a4f05ce3410ec07e9df12c9dcd8b1f))
* enhance phase components with improved date handling and UI updates ([39a0b5b](https://github.com/onasunnymorning/domain-os/commit/39a0b5b90785d9399c36a279ff6e4dfc61527671))
* enhance phase timeline and card components with improved styling and status indicators ([6caf787](https://github.com/onasunnymorning/domain-os/commit/6caf78773772d1c59202a1845db5bcb649cdefc8))
* enhance PhaseConfigDiff and PhaseDetailDrawer to support detailed pricing and fee comparisons ([6921cf7](https://github.com/onasunnymorning/domain-os/commit/6921cf719f464da0d8b95a677e88c041319905cc))
* enhance PhaseCreateWizard and PhaseDetailDrawer with improved date handling and time display ([517df55](https://github.com/onasunnymorning/domain-os/commit/517df5561426c3435f7934e525dbf1ca42d0a8f7))
* Enhance PhaseDetailDrawer to display empty states for pricing and fees sections ([d49e6c0](https://github.com/onasunnymorning/domain-os/commit/d49e6c0a3a186944933ba0ab751c01acdda8c98b))
* enhance PhaseDetailDrawer with full phase data fetching and improved pricing/fees display ([3795313](https://github.com/onasunnymorning/domain-os/commit/37953137a12feccc7d8934c9d1c51063283cdbe6))
* enhance README with detailed commands and usage examples for escrow tool ([12d9880](https://github.com/onasunnymorning/domain-os/commit/12d98806e1c3566aeec7e09274a77aa6a5370127))
* enhance registrar sync workflow with detailed change reporting, state diffing, and bulk status updates ([6b47a2c](https://github.com/onasunnymorning/domain-os/commit/6b47a2c59e174fb976c439066090cbb3c1b371b1))
* enhance registrar synchronization by adding creation logic for new IANA registrars and improving ClID generation ([3f38b3c](https://github.com/onasunnymorning/domain-os/commit/3f38b3cc82f77962fe5445ccc45f53b9b6551ba1))
* env var registry with AST-based drift detection ([0e26ec5](https://github.com/onasunnymorning/domain-os/commit/0e26ec581ac38228561268f4e3bf3c1f333be167))
* env-driven DB and CORS config, frontend Dockerfile for Render deploy ([79a3fcf](https://github.com/onasunnymorning/domain-os/commit/79a3fcfc2c22c8b369599b69790295874cad4f2f))
* escrow analysis and import workflow ([782ff74](https://github.com/onasunnymorning/domain-os/commit/782ff747e7c63a0c0c20cabfa5b990eaa0fecaba))
* escrow import workflows and UI ([92cbaac](https://github.com/onasunnymorning/domain-os/commit/92cbaac626e04fb727bdb3951f31cbce73676d42))
* Implement add/remove fee functionality in PhaseDetailDrawer with API integration ([9b6bdc5](https://github.com/onasunnymorning/domain-os/commit/9b6bdc5dabe2b7f1cb75273f8fa37ffd018a3ec0))
* Implement agent navigation feature with auto-navigation and action buttons ([a440161](https://github.com/onasunnymorning/domain-os/commit/a440161c42e7c4717066b4860f42724926babb98))
* implement Ask Alpaca agent UI components and backend service integration while cleaning up documentation. ([3dbd824](https://github.com/onasunnymorning/domain-os/commit/3dbd8243de67a9887ba318d7b21bbc33474665b8))
* implement bulk create contacts functionality and improve error handling ([6d45f04](https://github.com/onasunnymorning/domain-os/commit/6d45f041517cebc3465d8d2276cd81699b35db14))
* Implement bulk import functionality for contacts, hosts, and domains via admin API ([9767f43](https://github.com/onasunnymorning/domain-os/commit/9767f433fd008e4bbbce4d85a6b5234af749351a))
* implement bulk registrar creation and add chunk size option for import ([037cf50](https://github.com/onasunnymorning/domain-os/commit/037cf509f03a2ef7dd229b4eb26195c1377b8dce))
* implement BulkCreate method in ContactRepository for batch contact creation + add corresponding tests ([a6e8f4e](https://github.com/onasunnymorning/domain-os/commit/a6e8f4efc19700421846f094223b91674a42dca2))
* implement BulkCreate on HostReposiotry and add gofakeit package for testing ([dd977dc](https://github.com/onasunnymorning/domain-os/commit/dd977dc62d58073abdc6925237973acaea773e6a))
* implement comprehensive workflow orchestration system with new API endpoints, frontend management dashboard, and registry infrastructure ([fc12be4](https://github.com/onasunnymorning/domain-os/commit/fc12be479e2cb76c0e2e3000355fc7be4366faa7))
* Implement contact import functionality and related database schema updates ([be36e78](https://github.com/onasunnymorning/domain-os/commit/be36e785e56bb6b20104a09255b5cc7849a848b8))
* implement cursor pagination and filtering for ListRegistryOperators ([4c391b8](https://github.com/onasunnymorning/domain-os/commit/4c391b87099d503d62b8186ed1d6478b81b6e32d))
* implement daily synchronization schedule for registrars and update import command ([546681c](https://github.com/onasunnymorning/domain-os/commit/546681caf12752524881384e1e793ee7c6ff6995))
* implement DeepCopy methods and RegistrarService Lifecycle logging ([dffb9d8](https://github.com/onasunnymorning/domain-os/commit/dffb9d84a03350cd43ca837636b510ba41a0e307))
* implement EPP login and logout command handling with XML responses ([b31a500](https://github.com/onasunnymorning/domain-os/commit/b31a500ce4204df44e9d83d820e0c836cc9861aa))
* implement event-driven updates for Phase and TLD lifecycle events and introduce new event relay and pruning workflows. ([5b11087](https://github.com/onasunnymorning/domain-os/commit/5b11087094e2e8c143592cb2a4975de8216a7f14))
* implement filrtering on ListPremiumList repository ([cd3319c](https://github.com/onasunnymorning/domain-os/commit/cd3319ca3d1e0a878222515f73f51a03c4aa2409))
* implement filtering in ListNNDNs method with NameLike, TldEquals, ReasonEquals, and ReasonLike options ([5aa92f0](https://github.com/onasunnymorning/domain-os/commit/5aa92f04e17773717abcf6b41ed9ec24da96be07))
* implement formalized bucket storage configuration, S3 client separation, and automated deployment contract generation ([00e3de0](https://github.com/onasunnymorning/domain-os/commit/00e3de01c26f12714434b99df44d56dac30e326e))
* Implement GetQuote functionality in DomainService and add corresponding REST endpoint under /domains ([6692409](https://github.com/onasunnymorning/domain-os/commit/66924092b4c5077dd5e07ecddde899275f04b1ee))
* implement global search functionality with command palette integration ([8cb9e4a](https://github.com/onasunnymorning/domain-os/commit/8cb9e4ac01caf1d1154ed049f338ad0dd69cc34d))
* Implement hooks for fetching and managing phases with React Query ([fa4cb10](https://github.com/onasunnymorning/domain-os/commit/fa4cb100b923e9fd58cbc00fd5bc3778b41fd09d))
* implement IANA status management for registrars, including API endpoint and workflow updates ([fd20814](https://github.com/onasunnymorning/domain-os/commit/fd208149a4ff318eac8520fe9927e2a140945cfc))
* implement import command for ICANN and IANA registrars with initial README ([67504d1](https://github.com/onasunnymorning/domain-os/commit/67504d1db4106b365d90adbf610523b541e94882))
* implement inclusive start, exclusive end semantics for phase timing and update related tests ([7940b1a](https://github.com/onasunnymorning/domain-os/commit/7940b1acfef3df79f3eb7c24dd9ad53409951764))
* Implement ListRestoredDomains activity and update /domains/restored response structure ([3ceffd5](https://github.com/onasunnymorning/domain-os/commit/3ceffd5f66b437fbb4857ce8afef9897e2ba3a6d))
* Implement ListRestoredDomains and CountRestoredDomains endpoints in DomainController ([5373522](https://github.com/onasunnymorning/domain-os/commit/5373522fe28d96b0aab5cbfe8062aed12def1a82))
* implement MCP server support and vendor required Go SDK dependencies ([fdc488e](https://github.com/onasunnymorning/domain-os/commit/fdc488eaf7f1b8f5766e19313731604a81b02b59))
* implement MCP server transport support, add automated release management, and introduce Agent Alpaca documentation and build versioning. ([d3c6f33](https://github.com/onasunnymorning/domain-os/commit/d3c6f3382a71d062f14cf1c4f97919fd805a4c62))
* implement MOSAPI client methods for querying available measurement days, months, and years; add response structures ([8cb22b0](https://github.com/onasunnymorning/domain-os/commit/8cb22b055fb0b13524b1d76e2a6e2bd9767df9af))
* Implement NNDN import and improve phase ending UI, DNSSEC algorithm display, and temporary file handling. ([6ea4eaa](https://github.com/onasunnymorning/domain-os/commit/6ea4eaaa5ebcb8798aa065c8b5da4967389a7881))
* Implement Phase Timeline component with categorized phases and detail drawer ([fa4cb10](https://github.com/onasunnymorning/domain-os/commit/fa4cb100b923e9fd58cbc00fd5bc3778b41fd09d))
* Implement policy and price editing workflows in PhaseDetailDrawer ([9fb9be2](https://github.com/onasunnymorning/domain-os/commit/9fb9be22acb1b03a02befc3ba200bce5dc202130))
* Implement Popover component for displaying contextual information ([fa4cb10](https://github.com/onasunnymorning/domain-os/commit/fa4cb100b923e9fd58cbc00fd5bc3778b41fd09d))
* implement PostHog analytics for user events, add batch domain processing workflows, and include database utility scripts ([4f06463](https://github.com/onasunnymorning/domain-os/commit/4f06463dffc85c6bf1466cd7b2b1af4cfe0ef66b))
* implement PrettyPrint method for MeasurementDetailsResponse to enhance output formatting ([fde850a](https://github.com/onasunnymorning/domain-os/commit/fde850aa19a7efcb460e86db3cd3ee8c02596d86))
* implement registrar accreditation management, including API and UI updates for adding and de-accrediting registrars ([7c638a5](https://github.com/onasunnymorning/domain-os/commit/7c638a5f1acdcd32a2241c3dc6cdb2d5f27b5c01))
* implement registrar sync workflow and add dialog for workflow status ([6f2a665](https://github.com/onasunnymorning/domain-os/commit/6f2a665f21aca2843c7baaa57d9a077166e86fac))
* implement registrar synchronization with IANA repository and add status update logic ([91ef71c](https://github.com/onasunnymorning/domain-os/commit/91ef71cdcb3fa85682819449337ff33a2f8a4452))
* implement registrar synchronization workflow and related activities ([9936d8e](https://github.com/onasunnymorning/domain-os/commit/9936d8e6654f054ddb5680e0674418f0acdaeecb))
* implement server-side event search with cursor-based pagination and frontend integration ([c8ea0c8](https://github.com/onasunnymorning/domain-os/commit/c8ea0c897df27a0b688caaf8b9518704b7307f37))
* Implement shared `DataTable`, `ListPageLayout`, `SearchFilter`, and `DeleteConfirmDialog` components, and refactor the registry operators and TLDs pages to utilize ([fa2b150](https://github.com/onasunnymorning/domain-os/commit/fa2b150a12d89201fa5413d5becbbade7aef43bc))
* implement snapshotting, Spec5 sweep, and registrar seeding workflows while deprecating legacy schedules and Metabase deployment assets. ([55172b4](https://github.com/onasunnymorning/domain-os/commit/55172b42518926bc5ec5e886ec5904c1175061e0))
* Implement TLD deletion with confirmation dialog and enhance domain import to include domain status information. ([efa0659](https://github.com/onasunnymorning/domain-os/commit/efa0659bb24ca103208e9feb47ace3f42fa2eda9))
* Implement TLD management features ([644761a](https://github.com/onasunnymorning/domain-os/commit/644761add842a9b306da7c02e19280047e4ffec1))
* implement tombstone archival, zone slaving, and serial drift detection systems with supporting frontend interfaces and documentation. ([3622ea9](https://github.com/onasunnymorning/domain-os/commit/3622ea9ed223bf7c772f49c8f983245ca0680d8a))
* implement tombstone management, zone slaving services, and serial drift detection workflows with associated frontend interfaces. ([0a18eca](https://github.com/onasunnymorning/domain-os/commit/0a18eca3abd5a1c85362a6b251fee44b3504769c))
* implement UnSetDomainStatus Activity for removing domain statuses and add corresponding tests ([f9fac2c](https://github.com/onasunnymorning/domain-os/commit/f9fac2c0a641e6f9119d11800a4c66c5813f7f27))
* Improve domain detail page by adding registrar links, a copy button, and refining domain age presentation. ([b178ba9](https://github.com/onasunnymorning/domain-os/commit/b178ba993f447d9451c1e37abe628a3dd3ce9da3))
* improve phase drawer handling and URL management in PhaseTimeline component ([2d68e3c](https://github.com/onasunnymorning/domain-os/commit/2d68e3c0b40acf207a26de6cd43178dcf8c9bbc7))
* infra update ([c365cac](https://github.com/onasunnymorning/domain-os/commit/c365cac04878bd8058dfba176b1e87022cfe1f4e))
* integrate Auth0 authentication into DnssecPage and secure API requests with dynamic access tokens ([221887a](https://github.com/onasunnymorning/domain-os/commit/221887a3b326dc806509ba9e97d98375f27971c9))
* integrate PostHog analytics and refactor RestoreWorkflow to support batch processing with real-time progress monitoring. ([aa3c790](https://github.com/onasunnymorning/domain-os/commit/aa3c79036c917fad14328c99de2ed15c2b3c33ec))
* Introduce correlation ID in activities and workflows + cli (calling apps) ([18bd2e4](https://github.com/onasunnymorning/domain-os/commit/18bd2e4367abe4204831eee69fc7b5f31cd827a5))
* Introduce DNSSEC visualization and new domain, TLD, and registrar widgets. ([3289a1f](https://github.com/onasunnymorning/domain-os/commit/3289a1fcdfb0926d3048f65c1e2668cb03312e61))
* introduce ListItemsQuery for improved query handling ([5d546ea](https://github.com/onasunnymorning/domain-os/commit/5d546ea2b22e77d1fea1dd15f6b2faaa95020e0e))
* introduce RegistrarListItem type and update related methods for improved registrar listing ([2a8b994](https://github.com/onasunnymorning/domain-os/commit/2a8b9949e0e255aa4d7aea8c298580dcea3c9d32))
* introduce RoidService interface and its mock implementation for testing ([b8ad8e3](https://github.com/onasunnymorning/domain-os/commit/b8ad8e334ff241be69ab661da2f18348c497a96a))
* make Reason field required in CreateNNDNCommand and set default value in FromRDENNDN method ([cf77685](https://github.com/onasunnymorning/domain-os/commit/cf77685094c5df18d4ca9aec46ff5089c40f281d))
* make Reason field required in CreateNNDNCommand and set default… ([d9120ec](https://github.com/onasunnymorning/domain-os/commit/d9120ec7f63fdc2d4177fc4ecd1ef9ba61210660))
* migrate storage configuration to STORAGE_* environment variables with legacy MINIO_* fallback and add IAM authentication support ([804387c](https://github.com/onasunnymorning/domain-os/commit/804387c053159e9d038b3555e829eea7180ae142))
* Normalize domain and host names by trimming trailing dots and whitespace in AddHostToDomain functions ([107a0cf](https://github.com/onasunnymorning/domain-os/commit/107a0cfe451a9516d2d111896619febe3102a9d6))
* redesign TLD and Registry Operator detail pages for improved document-like presentation and user experience ([fbcfe7f](https://github.com/onasunnymorning/domain-os/commit/fbcfe7fabfcbaaf90eafff2e4516ce9761164edf))
* refactor domain counting logic to accept filters and improve query handling ([4c30c11](https://github.com/onasunnymorning/domain-os/commit/4c30c1157a60358629b9e5bb5521cd0c9d878f93))
* refactor domain status commands to use ToggleDomainStatusCommand and update related activities and tests ([29782a6](https://github.com/onasunnymorning/domain-os/commit/29782a63080c676b6807c25cfbde3c544fa4eaea))
* refactor List method in RegistrarService and RegistrarRepository to use ListItemsQuery for improved filtering ([0553566](https://github.com/onasunnymorning/domain-os/commit/0553566f4e16d4e83383dfcf83767869de70e420))
* refactor ListContacts and ListHosts methods to improve filter handling and pagination logic ([d284e2c](https://github.com/onasunnymorning/domain-os/commit/d284e2cc9f7c976507c0b7d5a30261467225f131))
* refactor ListContacts method to use ListItemsQuery for improved pagination and filtering ([3d7741e](https://github.com/onasunnymorning/domain-os/commit/3d7741e9a975d2daabd460d7dcb8b774410628ae))
* refactor ListHosts method to use ListItemsQuery for improved parameter handling ([3a91f34](https://github.com/onasunnymorning/domain-os/commit/3a91f348ee79b9b7e9d0f332cebfd9e68262f617))
* refactor ListLabels method to use ListItemsQuery for improved filtering and pagination ([e523fe6](https://github.com/onasunnymorning/domain-os/commit/e523fe6eb8cd67f8c79dc7d10ee0fc3ccad1170e))
* Refactor metadata display for consistency in Registry Operators and TLD detail pages ([08629e7](https://github.com/onasunnymorning/domain-os/commit/08629e73d62417a2898c10c5ccc261d8d9f4f519))
* refactor Spec5 service and repository to use ListItemsQuery for pagination and filtering ([ec57e52](https://github.com/onasunnymorning/domain-os/commit/ec57e5271d77310d5c2d5f3208e8e9636e5e3508))
* refactor TLD listing to use ListTldQuery for improved pagination and filtering ([6288f0d](https://github.com/onasunnymorning/domain-os/commit/6288f0dec43754377357b5ce9e18d4ae36e718af))
* remove rabbitMQ and event generation in controllers ([a6bd9c1](https://github.com/onasunnymorning/domain-os/commit/a6bd9c10062618a3effc557d441469e316723f2e))
* replace OpenAI SDK with Anthropic SDK and implement askg orchestration components ([b504581](https://github.com/onasunnymorning/domain-os/commit/b5045810ca29f3d1c05b4055ce00bf170c123c56))
* restore workflow ([d085965](https://github.com/onasunnymorning/domain-os/commit/d085965abceb59bc8b1e59a15012cf96c4354272))
* small change to logging + vendor ([ad4b54b](https://github.com/onasunnymorning/domain-os/commit/ad4b54b5cf8b29e73476008add095659b1213fab))
* tld cleanup workflow, UI and refresh Tilt config ([9d12abb](https://github.com/onasunnymorning/domain-os/commit/9d12abb58ea4eb64289ee4132641ab61d112c343))
* unify escrow import workflow and enhance frontend UI with new dashboard components and progress tracking ([02a8067](https://github.com/onasunnymorning/domain-os/commit/02a80679d0a691a7e899f2ecf6bad6c16ad7142a))
* update app version to 0.2.2 and add flag to ignore errors during import analysis ([5a2b21d](https://github.com/onasunnymorning/domain-os/commit/5a2b21d361732c988b9e5ac9cc2647940192944f))
* Update application branding to "Alpaca Names" in layout and header components ([f84f2a2](https://github.com/onasunnymorning/domain-os/commit/f84f2a2067954575ec1511f2d437fe491feb66db))
* update Count method to return int64 instead of int for NNDNs and add filtering support in controller ([3e83ac9](https://github.com/onasunnymorning/domain-os/commit/3e83ac92a26a0642ce85702f4d40eb59610c1165))
* update CountTLDs method to accept filters for improved counting functionality ([2e523b3](https://github.com/onasunnymorning/domain-os/commit/2e523b33d234a4a4f6f80d5510a95b0cb793757b))
* update CreateTLD method to return TLD entity and improve error handling ([c96087a](https://github.com/onasunnymorning/domain-os/commit/c96087a80092d16b5294142396e886100c529fe6))
* Update Dockerfile to create a non-root user for running the application ([1b47215](https://github.com/onasunnymorning/domain-os/commit/1b47215fb2ff59dcf42164e73be1aa9270e24a7c))
* Update Dockerfiles to create non-root user for application execution ([e556b3e](https://github.com/onasunnymorning/domain-os/commit/e556b3eefa1f6cd9458053a4e064ece5907352ec))
* update DomainRoiD type to RoidType for improved type safety in domain transfers ([e25f952](https://github.com/onasunnymorning/domain-os/commit/e25f95231333636e88799ea2a0913803a791b71c))
* update functionality in activities and restoreWorkflow ([4137f1e](https://github.com/onasunnymorning/domain-os/commit/4137f1e6f1644e640f876441052ccd06cdf200f9))
* update Go base image to 1.24.1 and add Helm chart for workers ([f1398ec](https://github.com/onasunnymorning/domain-os/commit/f1398ec8a1b7343409fb353051a2dc2a649ee0ed))
* update IANA registrars retrieval to include base URL and API token, and switch logger to production mode ([03c8d7a](https://github.com/onasunnymorning/domain-os/commit/03c8d7ac0470ff72cb57eb9bc8c84689402157f9))
* update JWT token handling to use environment variable for API_TOKEN ([0164723](https://github.com/onasunnymorning/domain-os/commit/0164723518a5a9ddb295d1a092c74b8deccae66d))
* update ListTLDs method to return cursor for pagination support ([3c152bc](https://github.com/onasunnymorning/domain-os/commit/3c152bc49cd9a32262af3463d1b1a927252cfa17))
* update Makefile help menu and enhance stack management commands ([f6cc338](https://github.com/onasunnymorning/domain-os/commit/f6cc33869d3b2e618427b9c5f4d64f75cb99db9b))
* update MosapiClientConfig for certificate-based authentication and OTE environment ([2c2391a](https://github.com/onasunnymorning/domain-os/commit/2c2391aa5d1765706636cefad2e38e59524249a4))
* update query parameter names in ListContacts filter for consistency and add ClidEquals filter ([5886495](https://github.com/onasunnymorning/domain-os/commit/5886495796436f29ae4804051a72e358fdbe3085))
* update README and environment configuration for improved setup instructions and clarity ([9e31d4d](https://github.com/onasunnymorning/domain-os/commit/9e31d4d5eed991c6e5ba098edb14234a27f2afd8))
* update registrar creation to return entity and enhance API documentation ([f7b17cc](https://github.com/onasunnymorning/domain-os/commit/f7b17cc364342cc28fc63c161de85bf60948bc5b))
* update RenewDomain function to support forced renewal option and add corresponding tests ([598552a](https://github.com/onasunnymorning/domain-os/commit/598552ae672fdcc746ac226a317dd506be9b99e1))
* update RestoreWorkflow to handle PendingRestore domains and improve logging ([2a6f2f7](https://github.com/onasunnymorning/domain-os/commit/2a6f2f7606adea999b5fba93edcfc9e6048cb387))
* Update RestoreWorkflow to use RenewDomainCommand for domain renewal ([c048e17](https://github.com/onasunnymorning/domain-os/commit/c048e17211d4e8d732e14be7e9b27a717d536111))
* update success response types in accreditation endpoints ([ae808e4](https://github.com/onasunnymorning/domain-os/commit/ae808e4b5515529097ae23f4eeeaf09d3f7b7d3c))
* update TLD creation to include RyID and adjust related tests ([6df8f04](https://github.com/onasunnymorning/domain-os/commit/6df8f04be0611a2d496e1eb2b1c817542a575dec))
* Upgrade Docker build-push action to v6 in CI workflows ([9ba85b4](https://github.com/onasunnymorning/domain-os/commit/9ba85b437485489c45034a0e97c755465cf420ba))


### Bug Fixes

* add ADMIN_TOKEN environment variable to merge workflow ([127d7c0](https://github.com/onasunnymorning/domain-os/commit/127d7c0e6a3a97a83f496f5946f01c23bee60e15))
* add ADMIN_TOKEN to environment variables in CI workflow ([9490375](https://github.com/onasunnymorning/domain-os/commit/9490375f64ef26bd9ebd75422a23cecb1ca4a8eb))
* add APIKey to all Temporal client configs for Cloud auth ([ab0373d](https://github.com/onasunnymorning/domain-os/commit/ab0373d02b2ddf235fde98e844d948f5d32d54ba))
* add defaults to BASEURL init() to prevent 'http://:' URLs ([05c968f](https://github.com/onasunnymorning/domain-os/commit/05c968fc2670057336b5f76d13ef1b9cf8749014))
* Add log import to measurement query files for improved logging capabilities ([a428676](https://github.com/onasunnymorning/domain-os/commit/a42867670510e7eb2ac9a35c15a042d3f36bdc5d))
* add NEXT_PUBLIC_API_TOKEN as build arg for client-side auth ([d2aad4a](https://github.com/onasunnymorning/domain-os/commit/d2aad4a388e5288f8adb383c31f1ba4208bf1e46))
* add nil checks for rateLimiter to prevent nil pointer dereference in connection handling ([6d6ae27](https://github.com/onasunnymorning/domain-os/commit/6d6ae2757fdf081c0edbd62cac0465d096af1bf3))
* **ci:** unbreak image builds and clear Trivy HIGH/CRITICAL findings ([f3dcf44](https://github.com/onasunnymorning/domain-os/commit/f3dcf448ad08b9851040939dd824cf7f0c84314d))
* Clarify Restore method documentation in Domain entity to improve understanding of its functionality and error handling ([5d31ce8](https://github.com/onasunnymorning/domain-os/commit/5d31ce8fde1f743ae9f355817b238cf397679011))
* **contract:** declare secrets explicitly, derive used_by, and add whois service ([84c0e7c](https://github.com/onasunnymorning/domain-os/commit/84c0e7c8dfde1c9f2dc438fde696da02231884ad))
* correct BulkCreate method in ContactService to avoid duplicates ([8260fa1](https://github.com/onasunnymorning/domain-os/commit/8260fa1c323517cdad185c1cb9416273bdc9586f))
* correct formatting issue in GetCreateCommands function ([fc35289](https://github.com/onasunnymorning/domain-os/commit/fc3528967a4415ad3d8796c62e804bfd999fd57a))
* correct JSON tag for AllowEscrowImport field in TLD struct ([65344e8](https://github.com/onasunnymorning/domain-os/commit/65344e8833f1f38cdec92308d3a815895fcc91cf))
* correct type for PageSize in PaginationMetaData and update test to include filter ([7aa1764](https://github.com/onasunnymorning/domain-os/commit/7aa176426d4127320b367dd849fbc3f0e206234c))
* correct typo in log message for retrieving existing registrars ([516fc25](https://github.com/onasunnymorning/domain-os/commit/516fc256a3e4ccf9aee3ac2ee42730ac90101409))
* disable npm cache in GitHub Actions to resolve jsdom compatibility issue ([8962d60](https://github.com/onasunnymorning/domain-os/commit/8962d6018473c98d2b0b5375dfdcb8f1b04cc6d7))
* downgrade jsdom version to 25.0.1 for compatibility ([9a004be](https://github.com/onasunnymorning/domain-os/commit/9a004be1bd0eb54f0082961ef75dac85a1843156))
* enable TLS for Temporal Cloud API Key auth ([160c760](https://github.com/onasunnymorning/domain-os/commit/160c760c94446e3ef0241fb68a91f561d1b723fb))
* enhance error handling for RoId filters and validation in domain repository ([9d635dd](https://github.com/onasunnymorning/domain-os/commit/9d635ddf459af105a08f6b1281c8cec59920e011))
* enhance error message for ICANN XML Spec5 Registry unmarshalling to indicate potential site maintenance or format changes ([9afd0ec](https://github.com/onasunnymorning/domain-os/commit/9afd0ec1a659613bedbf4cb0a63ef8a0c98f1f63))
* enhance integration test command with Postman requirements and cleanup steps ([ab3f4ec](https://github.com/onasunnymorning/domain-os/commit/ab3f4ec11a87132fe32c5f25a2128aee82f7602d))
* handle empty analysis JSON in registrar mapping import ([bf41f07](https://github.com/onasunnymorning/domain-os/commit/bf41f071ba3c333138a6a6322c2d519663bc3ccb))
* Handle ErrPhaseNotFound in GetQuote method to return a 400 status code ([c4ce2dd](https://github.com/onasunnymorning/domain-os/commit/c4ce2dde4e5719411752df502c2515816ee4bbd3))
* handle failed file moves in BuildStagingDatabase ([f07c3ee](https://github.com/onasunnymorning/domain-os/commit/f07c3ee02707a8684462258d8a9eeec958411eb6))
* implement Fix-CNIC01- try and correct status error and return warning ([7f009c6](https://github.com/onasunnymorning/domain-os/commit/7f009c6dfc6b21967178374748f9670568176397))
* improve error message for ICANN XML Spec5 Registry unmarshalling to include specific URL for better clarity ([0627e66](https://github.com/onasunnymorning/domain-os/commit/0627e66117cca19988a8af9c52b7b3e3e8161036))
* modify GetDomainByName call in PurgeDomain to include hosts so we can dissasociate the hosts if needed ([93c1596](https://github.com/onasunnymorning/domain-os/commit/93c15968022324d0ad8b704cde7338a5854adc0a))
* pin vite to v5.x and @vitejs/plugin-react to v4.x for vitest compatibility ([4ea0d0b](https://github.com/onasunnymorning/domain-os/commit/4ea0d0b69b5b47ea90c43481ddbdb3d62add3567))
* prevent infinite redirect loop in protected route during Auth0 callback processing and add test coverage ([2dab672](https://github.com/onasunnymorning/domain-os/commit/2dab67236034500ce9c2c115fee5f1fb43dc5983))
* prevent rendering of deleted domains and registrars in event feed links ([704134b](https://github.com/onasunnymorning/domain-os/commit/704134b3d6867b009db677c2e5ccbbe97aad5d61))
* set TLS ServerName for SNI on go-pg connections to Neon ([20c5a8e](https://github.com/onasunnymorning/domain-os/commit/20c5a8e00c9f9d35a30fd7bd6ce2336127b6e455))
* standardize ClID field naming to 'Clid' across filters and queries ([cc02fe2](https://github.com/onasunnymorning/domain-os/commit/cc02fe27bd4a6619983b5273fc25c5b4975cced2))
* standardize query parameter naming to 'pagesize' across controllers ([6bf910f](https://github.com/onasunnymorning/domain-os/commit/6bf910fa7522ecbd72c0793baa68ad8a78758e37))
* standardize tag naming for NNDN endpoint documentation ([de928ba](https://github.com/onasunnymorning/domain-os/commit/de928ba241e3f9c7bb9b97cbac37671215e69cd9))
* strip unsupported query params from DATABASE_URL for go-pg ([ee6e688](https://github.com/onasunnymorning/domain-os/commit/ee6e68886cae8813ac6ab2fdc9f28c5936a7c7bb))
* support API_URL in escrow activities' buildAdminAPIURL ([4ca2e17](https://github.com/onasunnymorning/domain-os/commit/4ca2e175c21fd94d1a86961ae76b72a1fc2b7ea2))
* support DATABASE_URL in DirectDBImporter ([b1394c1](https://github.com/onasunnymorning/domain-os/commit/b1394c16e188d0a74ca0272bbeecc2c2bfe650d4))
* update file path for ICANN registrars CSV in SyncRegistrarsWorkflow ([30893be](https://github.com/onasunnymorning/domain-os/commit/30893be0fa2b9e8b6c285b0f96a873012bfc7961))
* update IANA Registrars Tab to display "Last updated: Never" when count is 0 ([ef12659](https://github.com/onasunnymorning/domain-os/commit/ef126591e58bb4f8428ab33d6deeb20d60eb7ac0))
* Update IDNA label validation to use Registration.ToUnicode for i… ([5635622](https://github.com/onasunnymorning/domain-os/commit/5635622c046818312a53fe693ed07185f5dc397e))
* Update IDNA label validation to use Registration.ToUnicode for improved accuracy in DNS ([2ef326f](https://github.com/onasunnymorning/domain-os/commit/2ef326f2c64d3f632f4a4e1448bac79c83f78433))
* update integration test environment cleanup and docker-compose network configuration ([3a25919](https://github.com/onasunnymorning/domain-os/commit/3a259190aa3258ebab78a437ef644c91fd1a4b55))
* update isPhaseCurrent logic to correctly handle ongoing phases ([d9c8a6b](https://github.com/onasunnymorning/domain-os/commit/d9c8a6be29efd5e95aae33202fbf13f7aaec653a))
* update new registrar tests to expect default autoresenew to true and improve test container cleanup ([2d7cb90](https://github.com/onasunnymorning/domain-os/commit/2d7cb9092a59ffe10a26080ad926ce2fb118957b))
* update queries to use ILIKE for case-insensitive matching in List and Count methods ([94936ae](https://github.com/onasunnymorning/domain-os/commit/94936ae05ff1f27314fede276a9fec576d96012d))
* Update quote endpoint to /domains/quote and adjust tags accordingly - working integration tests ([d7e65eb](https://github.com/onasunnymorning/domain-os/commit/d7e65eb8c49b049315ca064c7152f2044ae9d0a0))
* update RyID validation schema to enforce character limits and ASCII compliance ([7c6518b](https://github.com/onasunnymorning/domain-os/commit/7c6518bb5f20474334f50b04027c48ab5505eda6))
* update section header for clarity on running the app with Docker Compose ([c9063be](https://github.com/onasunnymorning/domain-os/commit/c9063be0c98edb1bc04799d3e50d200fc88454cd))
* update welcome message to reflect correct application context ([a3a246a](https://github.com/onasunnymorning/domain-os/commit/a3a246aea73ff99b2e3368a12046552ae056b797))
* upgrade net lib + tidy and vendor ([f7a9cf5](https://github.com/onasunnymorning/domain-os/commit/f7a9cf5e0dcef21296225353fd29a16154429bd7))
* use Auth0 TokenManager in escrow adminAPIGet ([ba1e4ff](https://github.com/onasunnymorning/domain-os/commit/ba1e4ff9bbdefe2f72f83187d6ff14f1175ee6fe))
* use buildAdminAPIURL() in ResolveRegistrars ([518c085](https://github.com/onasunnymorning/domain-os/commit/518c085b99c80de788316a6a9f2287d290b493ea))


### Performance Improvements

* stream S3 → gzip → XML decoder without temp files ([f87fd65](https://github.com/onasunnymorning/domain-os/commit/f87fd6583114f99363b96d0b4da5bdaae75f729a))


### Miscellaneous Chores

* release 0.8.0 ([610b658](https://github.com/onasunnymorning/domain-os/commit/610b65883f9979bb6f0156771fd74045f0998a41))

## [Unreleased]


<a name="v0.6.1"></a>
## v0.6.1 - 2025-04-12
### Chore
- update comment for Phase entity to include reference link
- move startTestDBServer script for PostgreSQL database setup and cleanup scripts
- update example.env for database host and event stream configuration
- update ToQueryParams method documentation for various filter types to clarify conversion to query string
- remove redundant build and push steps for Event Consumer and EPP Client API in CI workflows
- bump crypto lib to 0.35.0 for https://scout.docker.com/vulnerabilities/id/CVE-2025-22869/org/geapex?s=golang&n=crypto&ns=golang.org%2Fx&t=golang&vr=%3C0.35.0
- cleanup
- update Alpine base image version to 3.21.3 in multiple Dockerfiles
- vendor
- vendor
- update Go module dependencies and versioning
- Enhance DomainRGPStatus with detailed comments for clarity on time periods
- Refactor quotes into domainService and remove quoteService and quoteController
- Refactor expiry-loop.go to use environment variables for API host and port
- Update default value for days in ListExpiringDomains method
- Set RenewedYears when creating a domain and in grace delete support
- Add support for output format selection in DNSController and TLDController
- Add Kafka environment variables for CI integration
- Add Kafka configuration to CI workflow

### Docs
- enhance BulkCreateContacts method documentation for clarity on error handling

### Feat
- add changelog template and configuration for version tracking
- refactor Spec5 service and repository to use ListItemsQuery for pagination and filtering
- add ListSpec5LabelsFilter struct and corresponding ToQueryParams method with tests refactor: rename TestToQueryParams to TestToNNDNQueryParams for clarity
- aedit json tags on ListItemResult
- implement filrtering on ListPremiumList repository
- add tests for filter extraction from context in premium and NNDN controllers
- add ID field to PremiumLabel entity and update related methods for consistency
- refactor ListLabels method to use ListItemsQuery for improved filtering and pagination
- add ListPremiumLabelsFilter and ListPremiumListsFilter with ToQueryParams method for query string conversion
- add ToQueryParams method to ListRegistrarsFilter for converting filters to query string
- refactor List method in RegistrarService and RegistrarRepository to use ListItemsQuery for improved filtering
- add Count endpoint to NNDNController with filtering options
- update Count method to return int64 instead of int for NNDNs and add filtering support in controller
- add Count method to NNDNService and NNDNRepository for counting NNDNs with optional filters
- add Count method to GormNNDNRepository for counting NNDNs with filters
- implement filtering in ListNNDNs method with NameLike, TldEquals, ReasonEquals, and ReasonLike options
- add Count method to RegistryOperatorRepository for counting with filters
- update CountTLDs method to accept filters for improved counting functionality
- refactor domain counting logic to accept filters and improve query handling
- update query parameter names in ListContacts filter for consistency and add ClidEquals filter
- refactor ListContacts and ListHosts methods to improve filter handling and pagination logic
- enhance ListContacts method with filtering options and add corresponding tests
- refactor ListContacts method to use ListItemsQuery for improved pagination and filtering
- add ListContactsFilter for query parameter construction and implement tests
- add filtering options to ListHosts endpoint
- add filtering capabilities to ListRegistryOperators endpoint
- add ListHostsFilter for query parameter construction and implement tests
- implement cursor pagination and filtering for ListRegistryOperators
- add indexing to DropCatch, RenewedYears, and AuthInfo fields in Domain and TLD structs
- update ListTLDs method to return cursor for pagination support
- refactor ListHosts method to use ListItemsQuery for improved parameter handling
- introduce ListItemsQuery for improved query handling
- remove rabbitMQ and event generation in controllers
- refactor TLD listing to use ListTldQuery for improved pagination and filtering
- update Go base image to 1.24.1 and add Helm chart for workers
- add labels to Kubernetes resources and clean up unused configurations
- infra update
- add Helm charts for various services and remove deprecated files
- small change to logging + vendor
- update app version to 0.2.2 and add flag to ignore errors during import analysis
- add AcceptDate to DomainTransfer and enhance approval logic with tests
- update README and environment configuration for improved setup instructions and clarity
- update DomainRoiD type to RoidType for improved type safety in domain transfers
- enhance domain transfer functionality with comprehensive checks and new transfer management
- add Helm charts for Metabase and Traefik with necessary configurations and resources
- implement bulk create contacts functionality and improve error handling
- add BulkCreate method to HostService and HostRepository for creating multiple hosts in a single transaction
- introduce RoidService interface and its mock implementation for testing
- add BulkCreate method to HostRepository Interface
- implement BulkCreate on HostReposiotry and add gofakeit package for testing
- add BulkCreateContacts endpoint to ContactController and implement BulkCreate method in ContactService
- add BulkCreate method to ContactService for batch contact creation
- implement BulkCreate method in ContactRepository for batch contact creation + add corresponding tests
- add BulkCreate method to DomainService and DomainRepository for bulk domain creation + expose in DomainController as endpoint
- add gitleaks scanning job to CI workflow for secret detection
- add lifecycle event logging for domain operations and introduce TransactionTypeUpdate
- implement DeepCopy methods and RegistrarService Lifecycle logging
- enhance CreateRegistrarCommand from IANARegistrar with GurID and RdapBaseURL, add validation for GurID, and update tests
- add IANARegistrarStatusUnknown and validation method, update registrar struct and tests to inclue IANAStatus
- update registrar creation to return entity and enhance API documentation
- add CreateRegistrar activity and update SyncRegistrarsWorkflow to handle reserved registrars
- add GetRegistrarListItems activity and update workflows to use bearer token for API requests
- update IANA registrars retrieval to include base URL and API token, and switch logger to production mode
- implement daily synchronization schedule for registrars and update import command
- add hourly synchronization schedule for registrars and update related workflows
- add registrar synchronization workflow and related activities for IANA registrars
- add RegistrarLifecycleEvent entity for event tracking and correlation
- implement bulk registrar creation and add chunk size option for import
- enhance registrar synchronization by adding creation logic for new IANA registrars and improving ClID generation
- implement registrar synchronization with IANA repository and add status update logic
- add email field to CreateRegistrarCommand and update related test assertions
- introduce RegistrarListItem type and update related methods for improved registrar listing
- add retagging step for sync worker in GitHub Actions workflow
- implement import command for ICANN and IANA registrars with initial README
- add initial data files and implement ICANN registrar CSV handling
- add SetTLDStatus and DeleteTLDStatus methods to TLDController for managing AllowEscrowImport status
- add AllowEscrowImport and EnableDNS fields to TLD, implement SetAllowEscrowImport method, and enhance error handling in TLDService
- make Reason field required in CreateNNDNCommand and set default value in FromRDENNDN method
- update CreateTLD method to return TLD entity and improve error handling
- update TLD creation to include RyID and adjust related tests
- add TLDs field to RegistryOperator and RyID field to TLD entity
- refactor domain status commands to use ToggleDomainStatusCommand and update related activities and tests
- add SetDomainStatus and UnSetDomainStatus activities with corresponding tests
- implement UnSetDomainStatus Activity for removing domain statuses and add corresponding tests
- add SetStatus and UnSetStatus methods to DomainService for managing domain statuses
- update RestoreWorkflow to handle PendingRestore domains and improve logging
- update RenewDomain function to support forced renewal option and add corresponding tests
- add ForceRenew method to domain service and controller for unconditional domain renewal
- enhance domain lifecycle management with restore schedule and activity updates
- update functionality in activities and restoreWorkflow
- Update RestoreWorkflow to use RenewDomainCommand for domain renewal
- Add RestoreWorkflow and ListRestoredDomains and RenewDomain activity
- Implement ListRestoredDomains activity and update /domains/restored response structure
- Implement ListRestoredDomains and CountRestoredDomains endpoints in DomainController
- Add ListRestoredDomains and CountRestoredDomains methods to DomainService and DomainRepository
- Add ListRestoredDomains and CountRestoredDomains methods to DomainRepository Interface
- Add ListRestoredDomains and CountRestoredDomains methods to DomainRepository
- Upgrade Docker build-push action to v6 in CI workflows
- Update Dockerfiles to create non-root user for application execution
- Update Dockerfile to create a non-root user for running the application
- Add PurgeDomain method to DomainService and implement domain purging logic + expose endpoint - working postman tests
- Add Clone method to Host and Domain entities for deep copying functionality include zap.logger DomainLifecycleEvents on relevant DomainService functions
- Implement GetQuote functionality in DomainService and add corresponding REST endpoint under /domains
- Add validation error for invalid domain label in phase and refactor domain check functionality
- Add quote retrieval functionality to domain check and lifecycle events
- Enhance domain lifecycle event logging with correlation ID and price points
- Introduce correlation ID in activities and workflows + cli (calling apps)
- Add correlation ID handling to workflows and activities + lifecycle cli
- Add IsRegistrarAccreditedForTLD method and response structure for accreditation checks
- Add support for client ID in ListExpiringDomains method
- Add DockerHub credentials for CI integration

### Fix
- upgrade net lib + tidy and vendor
- standardize tag naming for NNDN endpoint documentation
- standardize ClID field naming to 'Clid' across filters and queries
- standardize query parameter naming to 'pagesize' across controllers
- correct type for PageSize in PaginationMetaData and update test to include filter
- update queries to use ILIKE for case-insensitive matching in List and Count methods
- improve error message for ICANN XML Spec5 Registry unmarshalling to include specific URL for better clarity
- enhance error message for ICANN XML Spec5 Registry unmarshalling to indicate potential site maintenance or format changes
- enhance error handling for RoId filters and validation in domain repository
- implement Fix-CNIC01- try and correct status error and return warning
- correct BulkCreate method in ContactService to avoid duplicates
- update file path for ICANN registrars CSV in SyncRegistrarsWorkflow
- correct typo in log message for retrieving existing registrars
- correct formatting issue in GetCreateCommands function
- correct JSON tag for AllowEscrowImport field in TLD struct
- modify GetDomainByName call in PurgeDomain to include hosts so we can dissasociate the hosts if needed
- Handle ErrPhaseNotFound in GetQuote method to return a 400 status code
- Update quote endpoint to /domains/quote and adjust tags accordingly - working integration tests
- Update IDNA label validation to use Registration.ToUnicode for improved accuracy in DNS
- Clarify Restore method documentation in Domain entity to improve understanding of its functionality and error handling

### Refactor
- modify setDomainFilters to return modified query and handle errors in ListDomains and Count methods
- update setTldFilters to return modified query and handle errors in List and Count methods
- extract filter logic into separate function for improved readability and maintainability
-  pagination and filtering for ListNNDNs with ListItemsQuery struct
- remove indexing from DropCatch, RenewedYears, AllowEscrowImport, and EnableDNS fields in Domain and TLD structs
- remove redundant parameter documentation in DomainService methods
- streamline metadata handling in ListHosts and ListTLDs methods
- improve cursor pagination and filtering in ListDomains and ListTlds methods
- update docker-compose and repository methods for improved health checks and pagination
- rename ListTldQuery to ListTldsQuery for consistency and clarity
- rename SetAllowEscrowImport to ToggleAllowEscrowImport for clarity
- optimize BulkCreate method in HostService for better host slice handling
- update log messages in EscrowImportController for clarity on host duplication
- rename CreateDomain method to Create for consistency across domain repository + add BulkCreate to Domain repository
- rename CreateDomain method to Create for consistency
- remove CreateRegistrarCommandResult and update API documentation to reflect changes in response type + working postman tests
- rename ICANN and IANA related packages and files for clarity
- Update endpoint for PurgeDomain method to use Purge endpoint instead of Admin Delete
- Enhance logging for domain lifecycle events with detailed messages
- Enhance DomainLifeCycleEvent struct with additional CorrelationID field and improved comments for clarity
- Replace string TransactionType with TransactionType type for improved type safety and clarity

### Test
- enhance ListTLD tests with filtering capabilities and pagination adjustments
- improve expiry date validation in domain transfer tests
- Enhance Clone tests for Domain and Host entities with comprehensive test cases

### Pull Requests
- Merge pull request [#273](https://github.com/onasunnymorning/domain-os/issues/273) from onasunnymorning/244-implement-filter-functionality-on-entity-list-endpoints
- Merge pull request [#268](https://github.com/onasunnymorning/domain-os/issues/268) from onasunnymorning/267-security-update
- Merge pull request [#264](https://github.com/onasunnymorning/domain-os/issues/264) from onasunnymorning/infra-update
- Merge pull request [#262](https://github.com/onasunnymorning/domain-os/issues/262) from onasunnymorning/260-rework-escrow-import-to-use-batch-endpoints
- Merge pull request [#259](https://github.com/onasunnymorning/domain-os/issues/259) from onasunnymorning/255-bulk-create-endpoints
- Merge pull request [#257](https://github.com/onasunnymorning/domain-os/issues/257) from onasunnymorning/241-lost-commits
- Merge pull request [#254](https://github.com/onasunnymorning/domain-os/issues/254) from onasunnymorning/241-create-a-workflow-for-registrar-management
- Merge pull request [#252](https://github.com/onasunnymorning/domain-os/issues/252) from onasunnymorning/251-tld-status-flags
- Merge pull request [#250](https://github.com/onasunnymorning/domain-os/issues/250) from onasunnymorning/248-make-nndnreason-mandatory
- Merge pull request [#249](https://github.com/onasunnymorning/domain-os/issues/249) from onasunnymorning/85-link-tld-to-registryoperator
- Merge pull request [#246](https://github.com/onasunnymorning/domain-os/issues/246) from onasunnymorning/229-restoreworkflow---create-workflow-and-schedule-for-lifecycle-events
- Merge pull request [#232](https://github.com/onasunnymorning/domain-os/issues/232) from onasunnymorning/197-improve-logging-middleware
- Merge pull request [#224](https://github.com/onasunnymorning/domain-os/issues/224) from onasunnymorning/220-spike-idn-implementation
- Merge pull request [#222](https://github.com/onasunnymorning/domain-os/issues/222) from onasunnymorning/221-ensure-accreditation-is-present-in-register-endpoint
- Merge pull request [#219](https://github.com/onasunnymorning/domain-os/issues/219) from onasunnymorning/175-allow-thick-and-thin-registry-models
- Merge pull request [#217](https://github.com/onasunnymorning/domain-os/issues/217) from onasunnymorning/184-reorganize-api-documentation
- Merge pull request [#214](https://github.com/onasunnymorning/domain-os/issues/214) from onasunnymorning/213-deal-with-failed-renewals-and-expire-activities
- Merge pull request [#209](https://github.com/onasunnymorning/domain-os/issues/209) from onasunnymorning/208-purging-a-domain-with-hosts-fails-on-fk-constraint
- Merge pull request [#207](https://github.com/onasunnymorning/domain-os/issues/207) from onasunnymorning/204-create-a-workflow-to-update-fx-every-day
- Merge pull request [#206](https://github.com/onasunnymorning/domain-os/issues/206) from onasunnymorning/203-patch-domainexpire
- Merge pull request [#202](https://github.com/onasunnymorning/domain-os/issues/202) from onasunnymorning/201-re-work-expiryloop-to-use-canautorenew-endpoint-to-make-a-choice
- Merge pull request [#200](https://github.com/onasunnymorning/domain-os/issues/200) from onasunnymorning/198-expiryloop-and-purgeloop-testing-with-real-data
- Merge pull request [#195](https://github.com/onasunnymorning/domain-os/issues/195) from onasunnymorning/191-deploy-expiry-and-purge-workers
- Merge pull request [#192](https://github.com/onasunnymorning/domain-os/issues/192) from onasunnymorning/183-create-workflow-definitions-for-expiry-and-purge
- Merge pull request [#187](https://github.com/onasunnymorning/domain-os/issues/187) from onasunnymorning/186-upgrade-packages-to-fix-docker-scout-cves
- Merge pull request [#182](https://github.com/onasunnymorning/domain-os/issues/182) from onasunnymorning/180-the-expiry-loop
- Merge pull request [#174](https://github.com/onasunnymorning/domain-os/issues/174) from onasunnymorning/172-add-https-support
- Merge pull request [#171](https://github.com/onasunnymorning/domain-os/issues/171) from onasunnymorning/167-add-whois-endpoint-to-admin-api
- Merge pull request [#168](https://github.com/onasunnymorning/domain-os/issues/168) from onasunnymorning/165-autorenew
- Merge pull request [#164](https://github.com/onasunnymorning/domain-os/issues/164) from onasunnymorning/157-seeding-for-a-devdemos-system
- Merge pull request [#150](https://github.com/onasunnymorning/domain-os/issues/150) from onasunnymorning/149-add-count-function-to-tld-endpoint
- Merge pull request [#148](https://github.com/onasunnymorning/domain-os/issues/148) from onasunnymorning/147-fix-bug-in-docs
- Merge pull request [#145](https://github.com/onasunnymorning/domain-os/issues/145) from onasunnymorning/142-create-facility-to-add-rr-to-the-apex-zone
- Merge pull request [#144](https://github.com/onasunnymorning/domain-os/issues/144) from onasunnymorning/143-add-integration-tests-for-ns-and-glue-endpoints
- Merge pull request [#141](https://github.com/onasunnymorning/domain-os/issues/141) from onasunnymorning/139-host---address-association-can-create-duplicates
- Merge pull request [#140](https://github.com/onasunnymorning/domain-os/issues/140) from onasunnymorning/138-create-ns-record-endpoint
- Merge pull request [#137](https://github.com/onasunnymorning/domain-os/issues/137) from onasunnymorning/135-create-helm-deployment-of-existing-stack
- Merge pull request [#134](https://github.com/onasunnymorning/domain-os/issues/134) from onasunnymorning/133-fix-label-validator-to-allow-double-dash-except-in-pos-34
- Merge pull request [#131](https://github.com/onasunnymorning/domain-os/issues/131) from onasunnymorning/small-tweaks-messaging
- Merge pull request [#130](https://github.com/onasunnymorning/domain-os/issues/130) from onasunnymorning/118-create-messaging-infrastructure
- Merge pull request [#128](https://github.com/onasunnymorning/domain-os/issues/128) from onasunnymorning/125-escrow-import-is-not-linking-hosts-to-domains-and-therefore-the-inactive-flag-is-not-set
- Merge pull request [#126](https://github.com/onasunnymorning/domain-os/issues/126) from onasunnymorning/120-epp-server
- Merge pull request [#124](https://github.com/onasunnymorning/domain-os/issues/124) from onasunnymorning/122-dev-postgres-container---enable-ssl
- Merge pull request [#123](https://github.com/onasunnymorning/domain-os/issues/123) from onasunnymorning/119-vendor-code
- Merge pull request [#121](https://github.com/onasunnymorning/domain-os/issues/121) from onasunnymorning/helm
- Merge pull request [#116](https://github.com/onasunnymorning/domain-os/issues/116) from onasunnymorning/re-organize-repo
- Merge pull request [#115](https://github.com/onasunnymorning/domain-os/issues/115) from onasunnymorning/114-epp-client
- Merge pull request [#110](https://github.com/onasunnymorning/domain-os/issues/110) from onasunnymorning/108-pricepoint-calculation-logic
- Merge pull request [#109](https://github.com/onasunnymorning/domain-os/issues/109) from onasunnymorning/105-fx-stack--include-ctx
- Merge pull request [#106](https://github.com/onasunnymorning/domain-os/issues/106) from onasunnymorning/104-include-grandfathering-logic-in-price-check
- Merge pull request [#103](https://github.com/onasunnymorning/domain-os/issues/103) from onasunnymorning/101-pricecalulator
- Merge pull request [#102](https://github.com/onasunnymorning/domain-os/issues/102) from onasunnymorning/94-nndn-improvements
- Merge pull request [#100](https://github.com/onasunnymorning/domain-os/issues/100) from onasunnymorning/99-fix-uri-for-domain-renew-restore-endpoints
- Merge pull request [#98](https://github.com/onasunnymorning/domain-os/issues/98) from onasunnymorning/97-upgrade-go-version-for-security
- Merge pull request [#96](https://github.com/onasunnymorning/domain-os/issues/96) from onasunnymorning/77-ensure-price-and-fee-amounts-are-positive-numbers
- Merge pull request [#95](https://github.com/onasunnymorning/domain-os/issues/95) from onasunnymorning/68-spike-dropcatching
- Merge pull request [#93](https://github.com/onasunnymorning/domain-os/issues/93) from onasunnymorning/92-create-repository-to-access-fx-api
- Merge pull request [#91](https://github.com/onasunnymorning/domain-os/issues/91) from onasunnymorning/67-spike-grandfathering
- Merge pull request [#89](https://github.com/onasunnymorning/domain-os/issues/89) from onasunnymorning/87-create-registerdomain-renewdomain-entity-functions
- Merge pull request [#86](https://github.com/onasunnymorning/domain-os/issues/86) from onasunnymorning/78-errors-package-or-githubcompkgerrors
- Merge pull request [#80](https://github.com/onasunnymorning/domain-os/issues/80) from onasunnymorning/65-create-a-domain-price-endpoint
- Merge pull request [#79](https://github.com/onasunnymorning/domain-os/issues/79) from onasunnymorning/64-premium-price-implementation
- Merge pull request [#74](https://github.com/onasunnymorning/domain-os/issues/74) from onasunnymorning/63-create-accreditation-functionality
- Merge pull request [#73](https://github.com/onasunnymorning/domain-os/issues/73) from onasunnymorning/72-mosapi-client-library
- Merge pull request [#59](https://github.com/onasunnymorning/domain-os/issues/59) from onasunnymorning/46-create-an-escrow-framework-that-allows-importing-a-large-valid-rde-escrow-xml-file
- Merge pull request [#50](https://github.com/onasunnymorning/domain-os/issues/50) from onasunnymorning/43-make-phase-and-fee--price-names-slugs
- Merge pull request [#49](https://github.com/onasunnymorning/domain-os/issues/49) from onasunnymorning/44-increase-testing-on-phase-repository-to-and-from-functions
- Merge pull request [#48](https://github.com/onasunnymorning/domain-os/issues/48) from onasunnymorning/35-pass-down-ctx-from-tld-controller-all-the-way-to-the-repo
- Merge pull request [#47](https://github.com/onasunnymorning/domain-os/issues/47) from onasunnymorning/32-verify-all-input-timetime-objects-are-in-utc-on-existing-entities
- Merge pull request [#45](https://github.com/onasunnymorning/domain-os/issues/45) from onasunnymorning/30-create-price-and-fee-service-controller-and-endpoints
- Merge pull request [#42](https://github.com/onasunnymorning/domain-os/issues/42) from onasunnymorning/40-prevent-delete-tld-if-there-are-active-phases
- Merge pull request [#41](https://github.com/onasunnymorning/domain-os/issues/41) from onasunnymorning/29-create-phase-service-controller-and-endpoints
- Merge pull request [#39](https://github.com/onasunnymorning/domain-os/issues/39) from onasunnymorning/tests-cover-fix
- Merge pull request [#34](https://github.com/onasunnymorning/domain-os/issues/34) from onasunnymorning/26-create-repository-for-phase-and-sub-entities
- Merge pull request [#33](https://github.com/onasunnymorning/domain-os/issues/33) from onasunnymorning/25-link-phases-to-tld-as-gaphase-and-launchphase
- Merge pull request [#28](https://github.com/onasunnymorning/domain-os/issues/28) from onasunnymorning/24-add-phase-entity
- Merge pull request [#27](https://github.com/onasunnymorning/domain-os/issues/27) from onasunnymorning/23-add-fee-and-price-entities
- Merge pull request [#22](https://github.com/onasunnymorning/domain-os/issues/22) from onasunnymorning/18-admin-api-domain-endpoints
- Merge pull request [#17](https://github.com/onasunnymorning/domain-os/issues/17) from onasunnymorning/APOS-206_HOSTS
- Merge pull request [#16](https://github.com/onasunnymorning/domain-os/issues/16) from onasunnymorning/APOS-228_Postman-tests
- Merge pull request [#14](https://github.com/onasunnymorning/domain-os/issues/14) from onasunnymorning/APOS-226_PostmanCI
- Merge pull request [#13](https://github.com/onasunnymorning/domain-os/issues/13) from onasunnymorning/APOS-205-contract
- Merge pull request [#11](https://github.com/onasunnymorning/domain-os/issues/11) from onasunnymorning/APOS-222-singlePIbug
- Merge pull request [#12](https://github.com/onasunnymorning/domain-os/issues/12) from onasunnymorning/APOS-219-DOMREPO
- Merge pull request [#10](https://github.com/onasunnymorning/domain-os/issues/10) from onasunnymorning/APOS-221-DOCS
- Merge pull request [#9](https://github.com/onasunnymorning/domain-os/issues/9) from onasunnymorning/APOS-204-registrar
- Merge pull request [#8](https://github.com/onasunnymorning/domain-os/issues/8) from onasunnymorning/APOS-213-REPOTESTS
- Merge pull request [#7](https://github.com/onasunnymorning/domain-os/issues/7) from onasunnymorning/APOS-202-DOMAINS
- Merge pull request [#6](https://github.com/onasunnymorning/domain-os/issues/6) from onasunnymorning/APOS-192-HOSTS
- Merge pull request [#5](https://github.com/onasunnymorning/domain-os/issues/5) from onasunnymorning/APOS-193-Contact-Entities
- Merge pull request [#4](https://github.com/onasunnymorning/domain-os/issues/4) from onasunnymorning/APOS-202-Regsitrar-repo
- Merge pull request [#3](https://github.com/onasunnymorning/domain-os/issues/3) from onasunnymorning/APOS-194_RegistrarEntities
- Merge pull request [#2](https://github.com/onasunnymorning/domain-os/issues/2) from onasunnymorning/APOS-202_404insteadof500
- Merge pull request [#1](https://github.com/onasunnymorning/domain-os/issues/1) from onasunnymorning/APOS-175-NNDN


[Unreleased]: https://github.com/onasunnymorning/domain-os/compare/v0.6.1...HEAD
