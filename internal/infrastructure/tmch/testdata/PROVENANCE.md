# Test data

## rfc7848-signed-mark.xml

The `<smd:signedMark>` example of [RFC 7848](https://www.rfc-editor.org/rfc/rfc7848) §2.3, taken from the RFC's text with its page headers, page footers and one-column left margin removed. Nothing else was changed.

ICANN's test Clearinghouse signed it (issuer `ICANN TMCH TEST CA`, validator `Validator TMCH TEST CERT`; the certificate expired in 2018). It is the one signature in the tests that this code did not make.

Its signature over `<SignedInfo>` verifies with the certificate in the file. Its content digest does not: the RFC notes that the example's content was indented for print, and the original white space is not recoverable. `TestParseSignedMark_RFC7848Example` asserts both.
