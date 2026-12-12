package backup

import (
	"io"
	"locknote/internal/apperror"
)

const spaceReserve = 32 << 20

var ErrLowSpace = apperror.ErrLowSpace

func (service *Service) checkSpace(dir string, need uint64) (uint64, error) {
	probe := service.freeBytes
	if probe == nil {
		probe = availableBytes
	}
	free, err := probe(dir)
	if err != nil {
		return 0, err
	}
	if free < spaceReserve || free-spaceReserve < need {
		return 0, ErrLowSpace
	}
	return free - spaceReserve, nil
}

func (service *Service) CheckDataSpace(need int64) error {
	_, err := service.checkSpace(service.dataDir, uint64(need))
	return err
}

type guardedWriter struct {
	service   *Service
	dir       string
	output    io.Writer
	remaining uint64
}

func (writer *guardedWriter) Write(data []byte) (int, error) {
	if uint64(len(data)) > writer.remaining {
		budget, err := writer.service.checkSpace(writer.dir, uint64(len(data)))
		if err != nil {
			return 0, err
		}
		writer.remaining = min(budget, max(4<<20, uint64(len(data))))
	}
	written, err := writer.output.Write(data)
	writer.remaining -= uint64(written)
	return written, err
}
