package cronjob

import (
	"time"

	"github.com/alireza0/s-ui/database"
	"github.com/alireza0/s-ui/logger"
	"github.com/alireza0/s-ui/service"
)

type ResetTrafficJob struct {
	service.ClientService
	service.InboundService
	service.SettingService
}

func NewResetTrafficJob() *ResetTrafficJob {
	return &ResetTrafficJob{}
}

// Run reads the spec on every tick, so a saved schedule applies without a
// panel restart. globalResetLast holds the next armed boundary; 0 means none.
func (s *ResetTrafficJob) Run() {
	spec, err := s.SettingService.GetGlobalReset()
	if err != nil {
		logger.Warning("ResetTrafficJob: get schedule failed: ", err)
		return
	}
	if spec == "" || spec == "off" {
		return
	}
	// Save rejects a bad spec, so this only trips on one written before that
	// check existed. Debug, not Warning: it would repeat every minute.
	schedule, err := service.CronParser.Parse(spec)
	if err != nil {
		logger.Debug("ResetTrafficJob: invalid cron spec <", spec, ">: ", err)
		return
	}

	loc, err := s.SettingService.GetTimeLocation()
	if err != nil {
		logger.Warning("ResetTrafficJob: get time location failed: ", err)
		return
	}
	now := time.Now().In(loc)

	next, err := s.SettingService.GetGlobalResetLast()
	if err != nil {
		logger.Warning("ResetTrafficJob: get last reset time failed: ", err)
		return
	}
	if next > now.Unix() {
		return
	}

	// Skip missed periods, advancing to the first future occurrence.
	after := schedule.Next(now)
	if after.IsZero() {
		logger.Warning("ResetTrafficJob: schedule has no next occurrence")
		return
	}
	inboundIds, err := s.ClientService.ApplyGlobalReset(spec, next, after.Unix())
	if err != nil {
		logger.Warning("ResetTrafficJob: updating scheduled traffic reset failed: ", err)
		return
	}
	if next == 0 {
		logger.Info("ResetTrafficJob: next reset at ", after.Format(time.RFC3339))
		return
	}

	// Refresh re-enabled clients in place to preserve live QUIC sessions.
	if len(inboundIds) > 0 {
		if err = s.InboundService.UpdateInboundsUsers(database.GetDB(), inboundIds); err != nil {
			logger.Error("ResetTrafficJob: unable to update inbound users: ", err)
		}
	}
	logger.Info("ResetTrafficJob: traffic reset for all clients; next reset at ", after.Format(time.RFC3339))
}
