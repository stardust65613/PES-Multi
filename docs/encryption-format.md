# PES Encrypted File Format — Version 1

## 1. Purpose

This document specifies the binary container used by PES to store encrypted
file content. Version 1 uses AES-256-GCM with independently authenticated
records, a per-file nonce prefix, and an authenticated end-of-file (EOF) record.

The format is designed for streaming: a reader can process one bounded-size
chunk at a time rather than loading the entire file into memory.

## 2. Cryptographic parameters

| Parameter | Version 1 value |
|---|---:|
| Cipher | AES-256-GCM |
| DEK size | 32 bytes |
| GCM nonce size | 12 bytes |
| GCM authentication tag | 16 bytes |
| Nonce prefix | 8 random bytes per file |
| Record index | 32-bit unsigned integer, big-endian |
| Plaintext chunk size | 4 MiB |
| Integer byte order | Big-endian |

A fresh DEK is generated for each file. A fresh random nonce prefix is
generated for each encrypted file. A DEK/nonce-prefix pair must never be
reused to encrypt another file.

## 3. Header layout

The header is serialized as:

| Field | Size | Description |
|---|---:|---|
| Magic | 4 bytes | ASCII `PESF` |
| Format version | 2 bytes | `1` |
| File ID length | 2 bytes | Length of File ID in bytes |
| File ID | Variable | UTF-8 identifier; 1–1024 bytes |
| Chunk size | 4 bytes | `4,194,304` bytes |
| Nonce prefix | 8 bytes | Cryptographically random bytes |

All integer fields use unsigned big-endian encoding.

The header is structural metadata and is not independently trusted. The exact
serialized header bytes are included in the AAD of every data record and the
EOF record. Consequently, a change to any header byte causes record
authentication to fail during decryption.

The parser must reject:
- Incorrect magic bytes.
- Unsupported format versions.
- Empty or oversized File IDs.
- A chunk size other than 4 MiB.
- Truncated headers.

## 4. Record layout

After the header, the file contains zero or more data records followed by
exactly one EOF record.

### 4.1 Data record

| Field | Size | Description |
|---|---:|---|
| Record type | 1 byte | `0x01` |
| Chunk index | 4 bytes | Starts at zero and increases by one |
| Plaintext length | 4 bytes | 1 through 4 MiB |
| Ciphertext | Variable | `plaintext length + 16-byte GCM tag` |

The nonce is not stored in each record. It is derived as:

```text
nonce = nonce_prefix[8] || uint32_be(chunk_index)
```

The plaintext length is authenticated metadata. A reader must validate the
length before allocating a buffer or reading the ciphertext.

### 4.2 EOF record

| Field | Size | Description |
|---|---:|---|
| Record type | 1 byte | `0xFF` |
| Chunk index | 4 bytes | The next expected index |
| Plaintext length | 4 bytes | Must be zero |
| Ciphertext | 16 bytes | GCM tag for an empty plaintext |

The EOF record is authenticated with AES-256-GCM using an empty plaintext.
Its nonce is derived from the same per-file prefix and the next expected
record index. Its AAD identifies it as the final record.

The EOF record is mandatory, including for an empty file. An empty file
therefore consists of a header followed directly by an authenticated EOF
record at index zero.

## 5. Additional Authenticated Data (AAD)

Every record uses AAD constructed from:

```text
" PES:record:v1 "       // domain-separation label; spaces are explanatory
|| exact_header_bytes
|| record_type[1]
|| chunk_index[4, big-endian]
|| plaintext_length[4, big-endian]
|| final_flag[1]
```

The actual domain-separation label is the 13-byte ASCII string
`PES:record:v1`, without spaces.

`final_flag` is:
- `0x00` for a data record.
- `0x01` for the EOF record.

This binds each authentication tag to the file header, record type, record
position, declared plaintext length, and final-record state.

## 6. Required reader validation

A conforming reader must:

1. Parse and validate the complete header before processing records.
2. Require the first data record index to be zero.
3. Require every subsequent data record index to equal the next expected index.
4. Reject unknown record types.
5. Reject zero-length or oversized data records.
6. Derive the nonce from the header prefix and expected index.
7. Reconstruct AAD using the exact header bytes read from the file.
8. Authenticate each record before releasing its plaintext to the caller.
9. Require exactly one valid EOF record at the next expected index.
10. Reject missing EOF, truncated records, duplicate/out-of-order indices, and
    any bytes after the EOF record.

A reader must not treat physical end-of-file as a substitute for the
authenticated EOF record.

## 7. Integrity and truncation behavior

AES-GCM authentication detects modifications to ciphertext, the header, and
the authenticated record metadata. Sequential index validation detects
reordering, duplication, and gaps. The mandatory EOF record detects
truncation at a record boundary, while GCM detects truncation within a record.

The reader must not expose a record's plaintext until that record's GCM tag
has been successfully verified.

## 8. Key wrapping metadata

The file content DEK is wrapped separately using the Master Key. The wrapped
DEK metadata includes:

- `wrapped_dek`
- `wrap_nonce`
- `wrap_version`
- File ID
- File format version

The DEK wrapping AAD binds the wrapped key to the File ID and format version.
The wrapping version identifies the DEK-wrapping mechanism and is distinct
from the encrypted-file format version.

## 9. Versioning and compatibility

Version 1 uses the magic `PESF` and format version `1`.

Readers must reject unsupported versions rather than attempting to interpret
them as version 1. A future format version may change record layout,
cryptographic parameters, or metadata semantics, but must use an explicit
version and a separately reviewed parser.

## 10. Implementation status

The initial `format.go` implementation provides:
- Header creation, serialization, and parsing.
- Strict validation of version, File ID length, and chunk size.
- Deterministic nonce derivation from prefix and record index.
- AAD construction for data and EOF records.

The following are separate Encryption Engine responsibilities and must be
implemented by the streaming encryptor/decryptor:
- Writing and reading record framing and ciphertext.
- Enforcing sequential chunk indices.
- Encrypting/decrypting data records and the EOF record.
- Rejecting missing EOF and trailing bytes.
- Ensuring plaintext is emitted only after successful authentication.
