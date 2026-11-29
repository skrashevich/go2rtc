package camera

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/AlexxIT/go2rtc/pkg/hap"
)

const sessionIDSize = 16

func (s *Stream) recoverStaleStreams(acc *hap.Accessory) bool {
	if s.stateDir == "" {
		return false
	}
	released := false
	for _, service := range acc.Services {
		statusChar := service.GetCharacter(TypeStreamingStatus)
		var status StreamingStatus
		if statusChar == nil || statusChar.ReadTLV8(&status) != nil || status.Status != StreamingStatusInUse {
			continue
		}
		if s.recoverStaleStream(service) {
			released = true
		}
	}
	return released
}

func (s *Stream) recoverStaleStream(service *hap.Service) bool {
	file, _ := s.openSessionFile(service.IID, false)
	if file == nil {
		return false
	}
	defer file.Close()

	var id [sessionIDSize + 1]byte
	if n, err := file.ReadAt(id[:], 0); n != sessionIDSize || !errors.Is(err, io.EOF) {
		return false
	}
	endpoints := service.GetCharacter(TypeSetupEndpoints)
	var setup SetupEndpointsResponse
	if endpoints == nil || endpoints.ReadTLV8(&setup) != nil || setup.Status != 0 || setup.SessionID != string(id[:sessionIDSize]) {
		return false
	}
	// Some accessories omit the selected ID when a reservation never started.
	// If they do report it, require it to agree with the setup response.
	selected := service.GetCharacter(TypeSelectedStreamConfiguration)
	var config SelectedStreamConfiguration
	if selected == nil {
		return false
	}
	if selected.ReadTLV8(&config) == nil && config.Control.SessionID != "" && config.Control.SessionID != setup.SessionID {
		return false
	}
	return s.endSession(service, setup.SessionID) == nil
}

// The file is locked before sending Setup Endpoints and until the session ends.
// The OS drops the lock if the process dies. Keep the last ID for this slot so
// the next process can still check ownership if the accessory kept it reserved.
func (s *Stream) openSessionFile(iid uint64, create bool) (file *os.File, busy bool) {
	if s.stateDir == "" {
		return nil, false
	}
	flags := os.O_RDWR
	if create {
		if os.MkdirAll(s.stateDir, 0700) != nil {
			return nil, false
		}
		flags |= os.O_CREATE
	}
	c := s.client
	key := sha256.Sum256(fmt.Appendf(nil, "%q/%x/%q/%x/%d", c.DeviceID, c.DevicePublic, c.ClientID, sha256.Sum256(c.ClientPrivate), iid))
	path := filepath.Join(s.stateDir, fmt.Sprintf("%x", key))
	file, err := os.OpenFile(path, flags, 0600)
	if err != nil {
		return nil, false
	}
	locked, err := tryLockSessionFile(file)
	if !locked {
		_ = file.Close()
		return nil, err == nil
	}
	return file, false
}

func saveSessionID(file *os.File, id string) error {
	if _, err := file.WriteAt([]byte(id), 0); err != nil {
		return err
	}
	if err := file.Truncate(sessionIDSize); err != nil {
		return err
	}
	return file.Sync()
}
