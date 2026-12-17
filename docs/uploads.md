---
governs:
  paths: ['upload.go', 'upload_config.go', 'upload_multipart.go', 'upload_test.go', 'upload_public_test.go']
  shapes: [public-api, request-state, resource-ownership]
  verify: source
---

# Multipart uploads

`Uploads(c)` returns a copied slice in wire file order. `UploadedFile` exposes
`FieldName()`, `Filename()`, `ContentType()`, `Size()` and `Open()`. Metadata remains
usable after the request. Readers and Open require an active request; closed values
and readers report `ErrUploadClosed` through errors.Is. Each Open starts independently.
Bind supports UploadedFile, pointers and slices through the same field guards and
transaction policy as other forms. Repeated files cannot bind to a scalar. Text
fields have form priority over query and route. BodyOnly includes multipart fields.

To retain data, copy it during the request into caller-owned storage:

```go
files, err := nancygx.Uploads(c)
if err != nil { return err }
for _, file := range files {
    reader, err := file.Open()
    if err != nil { return err }
    _, copyErr := io.Copy(destination, reader) // destination is caller-owned
    closeErr := reader.Close()
    if err := errors.Join(copyErr, closeErr); err != nil { return err }
}
```

The immutable UploadConfig category defaults to MaxBodyBytes 33554432,
MaxFileBytes 16777216, MemoryBytes 1048576, MaxParts 1000 and TempDir empty
(the host temporary directory). Zero fields select defaults. Negative limits,
byte limits above 1073741824, parts above 1000000 and NUL in TempDir are rejected.
No directory is created or inspected at configuration time. Unusable TempDir is
a fatal configuration/infrastructure error during parsing. Include uses the
receiving app configuration.

MemoryBytes bounds aggregate retained file payload bytes. Files exceeding remaining
memory spill their prefix once and stream into server-generated CreateTemp files.
Client filenames, including directory spellings and decoded filename*, are metadata
only and never choose filesystem paths. Plain filename and single filename* parameters
are supported, with final UTF8 metadata validation. Numbered RFC2231 name/filename
continuations (such as filename*0* and filename*1*) are rejected, including valid
continuations; malformed encodings cannot fall back to a plain filename. Files may contain arbitrary binary bytes;
missing file Content-Type remains empty. Empty filename parameters still denote files.

MaxBodyBytes counts HTTP body octets including MIME framing, preamble and epilogue.
MaxFileBytes counts actual file bytes. Exact limits succeed. Every part counts toward
the smaller MaxParts/RequestConfig.ParameterLimit bound, and common MaxFields and
MaxCollectionElements bound retained multipart values. Text bytes separately count
against BindingConfig.MaxFormBytes. Limits do not trust Content-Length; nonseekable,
unknown-length and chunked bodies work. Parsing never rewinds, replaces or closes
the host body, and does not mutate native Form/PostForm/MultipartForm. Host-preparsed forms are supported with host ownership preserved; see the native
[host middleware parsing contract](binding.md#host-middleware-parsing).

The parser uses bounded counting reads, stdlib multipart.NextRawPart and bounded
spooling chunks. The stdlib additionally bounds MIME header parsing (10 MiB header
memory and normally 10000 headers per part); the aggregate transport cap applies
before these allocations. No whole raw body/file copy is cached. A bounded drain
after the final boundary accounts for epilogue bytes. Part transfer encoding permits
absent, binary, 7bit and 8bit raw bytes; other encodings are rejected. Field names and
text values require UTF8; MIME syntax, truncation and mixed file/text keys are fatal
even with IgnoreErrors. Parser/limit identity changes after consumption fail safely.

One owner registered with the existing DeferCleanup lifecycle tracks generated paths
and opened readers. Caller Close and request cleanup are idempotent. Parsing failure,
cancellation, disk faults and native Abort release all accumulated resources immediately;
normal completion, rejection, handler errors and panics release them at request finish.
Cleanup attempts every close/remove and records failures in CleanupErrors. No crash
recovery guarantee is provided. Cancellation is cooperative between reads and writes;
host read deadlines govern a blocking transport. Applications join their own worker
reads before the request ends.

Nancy v2.0.0 dbdbe9428caea06c17d34a507c9216fe35abadc4 HttpMultipart,
HttpMultipartBoundary and HttpFile provide the source roles. Go adapts seekable
substreams to bounded streaming storage and rejects limit overflow rather than silently
truncating. TestUploadMultipartLifetime covers preamble/epilogue, binary CRLF, repeated
fields, empty files and Unicode directory metadata; TestUploadLimitsAndFailureCleanup
covers exact aggregate/file/part limits; TestUploadMidStreamCleanup covers cancellation
and exact native Abort; TestUploadsNativeRequestLifetime covers native HTTP lifetime.
