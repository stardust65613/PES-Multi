package crypto

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// readRecordHeader reads the fixed-size record header.
func readRecordHeader(r io.Reader) (
	recordType byte,
	index uint32,
	plaintextLength uint32,
	err error,
) {
	var header [recordHeaderSize]byte

	_, err = io.ReadFull(r, header[:])
	if err != nil {
		if errors.Is(err, io.EOF) {
			return 0, 0, 0, ErrMissingEOF
		}

		return 0, 0, 0, fmt.Errorf(
			"%w: %v",
			ErrRecordTruncated,
			err,
		)
	}

	recordType = header[0]
	index = binary.BigEndian.Uint32(header[1:5])
	plaintextLength = binary.BigEndian.Uint32(header[5:9])

	return recordType, index, plaintextLength, nil
}

// readCiphertext reads ciphertext with a bounded, validated length.
func readCiphertext(
	r io.Reader,
	length uint32,
) ([]byte, error) {
	// The caller validates plaintext length before calling this function.
	// GCM ciphertext length = plaintext length + authentication tag.
	ciphertextLength := uint64(length) + 16

	if ciphertextLength > uint64(DefaultChunkSize)+16 {
		return nil, ErrInvalidRecordLength
	}

	ciphertext := make([]byte, int(ciphertextLength))

	if _, err := io.ReadFull(r, ciphertext); err != nil {
		return nil, fmt.Errorf(
			"%w: read ciphertext: %v",
			ErrRecordTruncated,
			err,
		)
	}

	return ciphertext, nil
}

// verifyNoTrailingData rejects any bytes after the authenticated EOF record.
func verifyNoTrailingData(r io.Reader) error {
	var extra [1]byte

	n, err := io.ReadFull(r, extra[:])

	if n > 0 {
		return ErrTrailingData
	}

	if errors.Is(err, io.EOF) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("check trailing data: %w", err)
	}

	return nil
}

// DecryptFile decrypts a PES v1 encrypted file into dst.
//
// Every data record is authenticated before its plaintext is written.
// The caller should write to a temporary destination and publish it only
// after this function returns nil, because a later record may still fail.
//
// The function does not close src or dst.
func DecryptFile(
	src io.Reader,
	dst io.Writer,
	dek []byte,
) error {
	if src == nil || dst == nil {
		return errors.New("source and destination must not be nil")
	}

	gcm, err := newFileGCM(dek)
	if err != nil {
		return err
	}

	// Parse header and retain its exact serialized bytes for AAD.
	fileHeader, headerBytes, err := ParseFileHeader(src)
	if err != nil {
		return fmt.Errorf("parse encrypted file header: %w", err)
	}

	var expectedIndex uint64

	for {
		recordType, index, plaintextLength, err := readRecordHeader(src)
		if err != nil {
			return err
		}

		// Every record must have exactly the next expected index.
		if expectedIndex > maxRecordIndex ||
			uint64(index) != expectedIndex {
			return fmt.Errorf(
				"%w: expected index %d, got %d",
				ErrRecordSequence,
				expectedIndex,
				index,
			)
		}

		switch recordType {
		case RecordTypeData:
			if plaintextLength == 0 ||
				plaintextLength > fileHeader.ChunkSize {
				return ErrInvalidRecordLength
			}

			// No data record may consume the reserved EOF index.
			if expectedIndex >= maxRecordIndex {
				return ErrRecordIndexLimit
			}

			ciphertext, err := readCiphertext(
				src,
				plaintextLength,
			)
			if err != nil {
				return err
			}

			aad, err := BuildRecordAAD(
				headerBytes,
				RecordTypeData,
				index,
				plaintextLength,
			)
			if err != nil {
				return fmt.Errorf("build data record AAD: %w", err)
			}

			nonce := BuildRecordNonce(
				fileHeader.NoncePrefix,
				index,
			)

			plaintext, err := gcm.Open(
				nil,
				nonce,
				ciphertext,
				aad,
			)
			if err != nil {
				return fmt.Errorf(
					"%w: data record %d",
					ErrDecryptFailed,
					index,
				)
			}

			// Only release plaintext after GCM authentication succeeds.
			if err := writeAll(dst, plaintext); err != nil {
				return fmt.Errorf(
					"write decrypted record %d: %w",
					index,
					err,
				)
			}

			expectedIndex++

		case RecordTypeEOF:
			if plaintextLength != 0 {
				return ErrInvalidRecordLength
			}

			// EOF record contains only the 16-byte GCM tag.
			ciphertext, err := readCiphertext(src, 0)
			if err != nil {
				return err
			}

			aad, err := BuildRecordAAD(
				headerBytes,
				RecordTypeEOF,
				index,
				0,
			)
			if err != nil {
				return fmt.Errorf("build EOF AAD: %w", err)
			}

			nonce := BuildRecordNonce(
				fileHeader.NoncePrefix,
				index,
			)

			plaintext, err := gcm.Open(
				nil,
				nonce,
				ciphertext,
				aad,
			)
			if err != nil {
				return fmt.Errorf(
					"%w: EOF authentication failed",
					ErrDecryptFailed,
				)
			}

			if len(plaintext) != 0 {
				return errors.New("EOF record must have empty plaintext")
			}

			// EOF is valid only if it is the final content in the file.
			if err := verifyNoTrailingData(src); err != nil {
				return err
			}

			return nil

		default:
			return fmt.Errorf(
				"%w: 0x%02x",
				ErrInvalidRecordType,
				recordType,
			)
		}
	}
}
