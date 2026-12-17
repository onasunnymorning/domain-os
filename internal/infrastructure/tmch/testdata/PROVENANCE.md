# Test data

## rfc7848-signed-mark.xml

The `<smd:signedMark>` example of [RFC 7848](https://www.rfc-editor.org/rfc/rfc7848) §2.3, taken from the RFC's text with its page headers, page footers and one-column left margin removed. Nothing else was changed.

ICANN's test Clearinghouse signed it (issuer `ICANN TMCH TEST CA`, validator `Validator TMCH TEST CERT`; the certificate expired in 2018). It is the one signature in the tests that this code did not make.

Its signature over `<SignedInfo>` verifies with the certificate in the file. Its content digest does not: the RFC notes that the example's content was indented for print, and the original white space is not recoverable. `TestParseSignedMark_RFC7848Example` asserts both.

## icann/

ICANN's test signed marks and the pilot Clearinghouse's trust data, as published for implementers of RFC 7848 and fetched unchanged on 2026-12-17. The index is ICANN's "Test SMDs repository" (`https://newgtlds.icann.org/sites/default/files/new-smd-test-repository-22nov22-en.pdf`), which says what each file is.

| File | Source | What ICANN says it is |
|---|---|---|
| `smd-active-22nov22-en.smd` | `https://newgtlds.icann.org/en/about/trademark-clearinghouse/` | Active, validator certificate not revoked, signature valid |
| `smd-revoked-22nov22-en.smd` | same | On the test SMD revocation list |
| `smd-invalid-22nov22-en.smd` | same | Signature invalid |
| `tmv-cert-revoked-22nov22-en.smd` | same | Validator certificate revoked |
| `smd-test-revocation-22nov22-en.csv` | same | The test SMD revocation list |
| `tmch_pilot.crt` | `https://ca.icann.org/tmch_pilot.crt` | The pilot TMCH CA certificate (testing only, valid to 2042) |
| `tmch_pilot.crl` | `http://crl.icann.org/tmch_pilot.crl` | The pilot CA's certificate revocation list |

The index links the CA files as `tmch_pilot-new.*`; since the 2023 CA transition they are served under the names above.

**These files expire.** The marks are valid to October 2027 and the revocation list to 6 April 2027. `TestParseSignedMark_ICANNTestRepository` fixes its clock at 2026-12-17, inside all of them, so it keeps passing; to test against fresh files, fetch them again and move the clock.
