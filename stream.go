package main

import (
	"bytes"
	"crypto/cipher"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"runtime"
	"sync"
	"time"
)

type encJob struct {
	index int
	data  []byte
}

type encResult struct {
	index      int
	sealedData []byte
	err        error
}

type decJob struct {
	index      int
	sealedData []byte
}

type decResult struct {
	index int
	data  []byte
	err   error
}

const ChunkSize = 4 * 1024 * 1024

func createChunkNonce(nonceSize int, idx uint64) ([]byte, error) {

	if nonceSize < 8 {
		return nil, errors.New("Nonce size too small")
	}
	nonce := make([]byte, nonceSize)
	binary.BigEndian.PutUint64(nonce[nonceSize-8:], idx)
	return nonce, nil
}

func encryptChunk(aead cipher.AEAD, idx int, data []byte) ([]byte, error) {
	nonce, err := createChunkNonce(aead.NonceSize(), uint64(idx))
	if err != nil {
		return nil, err
	}

	ciphertext := aead.Seal(nil, nonce, data, nil)
	out := make([]byte, len(nonce)+len(ciphertext))
	copy(out, nonce)
	copy(out[len(nonce):], ciphertext)
	return out, nil
}

func decryptChunk(aead cipher.AEAD, sealedData []byte) ([]byte, error) {

	sealedReader := bytes.NewReader(sealedData)
	nonce := make([]byte, aead.NonceSize())

	if _, err := io.ReadFull(sealedReader, nonce); err != nil {
		return nil, err
	}

	cipherLen := len(sealedData) - len(nonce)
	ciphertext := make([]byte, cipherLen)
	if _, err := io.ReadFull(sealedReader, ciphertext); err != nil {
		return nil, err
	}

	plaintext, err := aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, err
	}
	return plaintext, err
}

func writeOriginalChunk(dst io.Writer, payload []byte) error {
	_, err := dst.Write(payload)
	return err
}

func writeFramedChunk(dst io.Writer, payload []byte) error {
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(payload)))

	if _, err := dst.Write(lenBuf[:]); err != nil {
		return err
	}
	_, err := dst.Write(payload)
	return err
}

func EncryptStream(src io.Reader, dst io.Writer, gcm cipher.AEAD) error {
	start := time.Now()
	workers := runtime.NumCPU()
	if workers < 1 {
		workers = 1
	}

	jobs := make(chan encJob, workers*2)
	results := make(chan encResult, workers*2)
	readErrChan := make(chan error, 1)

	go func() {

		defer close(jobs)
		index := 0

		for {
			buf := make([]byte, ChunkSize)
			n, err := io.ReadFull(src, buf)

			if err == io.EOF {
				break
			}

			if err != nil && err != io.ErrUnexpectedEOF {
				readErrChan <- err
				return
			}

			jobs <- encJob{
				index: index,
				data:  buf[:n],
			}
			index++

			if err == io.ErrUnexpectedEOF {
				break
			}
		}

		readErrChan <- nil

	}()

	var wg sync.WaitGroup

	for range workers {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for job := range jobs {
				encryptData, err := encryptChunk(gcm, job.index, job.data)
				results <- encResult{
					index:      job.index,
					sealedData: encryptData,
					err:        err,
				}
			}
		}()
	}

	//Concurrent function to close the results channel when wait group is done
	go func() {
		wg.Wait()
		close(results)
	}()

	pending := make(map[int][]byte)
	nextIndex := 0

	for res := range results {
		if res.err != nil {
			return res.err
		}

		pending[res.index] = res.sealedData

		for {
			block, ok := pending[nextIndex]
			if !ok {
				break
			}
			delete(pending, nextIndex)
			if err := writeFramedChunk(dst, block); err != nil {
				return err
			}
			nextIndex++
		}
	}

	if readerr := <-readErrChan; readerr != nil {
		return readerr
	}
	fmt.Println(time.Since(start))
	return nil
}

func DecryptStream(src io.Reader, dst io.Writer, gcm cipher.AEAD) error {

	start := time.Now()
	workers := runtime.NumCPU()
	if workers < 1 {
		workers = 1
	}

	jobs := make(chan decJob, workers*2)
	results := make(chan decResult, workers*2)
	readErrChan := make(chan error, 1)

	go func() {
		defer close(jobs)
		index := 0
		for {
			var chunkLen uint32
			err := binary.Read(src, binary.BigEndian, &chunkLen)
			if err == io.EOF {
				break
			}
			if err != nil {
				readErrChan <- err
				return
			}

			data := make([]byte, chunkLen)

			_, err = io.ReadFull(src, data)
			if err == io.EOF {
				break
			}

			if err != nil {
				readErrChan <- err
				return
			}

			jobs <- decJob{
				index:      index,
				sealedData: data,
			}
			index++
		}
		readErrChan <- nil
	}()

	var wg sync.WaitGroup

	for range workers {

		wg.Add(1)

		go func() {
			defer wg.Done()
			for job := range jobs {
				data, err := decryptChunk(gcm, job.sealedData)
				results <- decResult{
					index: job.index,
					data:  data,
					err:   err,
				}
			}
		}()
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	pending := make(map[int][]byte)
	nextIndex := 0

	for res := range results {
		if res.err != nil {
			return res.err
		}

		pending[res.index] = res.data

		for {
			block, ok := pending[nextIndex]
			if !ok {
				break
			}
			delete(pending, nextIndex)
			err := writeOriginalChunk(dst, block)
			if err != nil {
				return err
			}
			nextIndex++
		}
	}

	if readChanErr := <-readErrChan; readChanErr != nil {
		return readChanErr
	}
	fmt.Println(time.Since(start))
	return nil
}
