# Local fixture certificate

These public test-only credentials come from curlPro capture/certs. They are
used exclusively by the loopback cookie test fixture, never by a
production service. BAS integration explicitly disables verification only
in its disposable test client; normal module defaults keep verification on.
