package sources

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// sendGroupAuto sends a followed group's Release on its own. One whose Source
// has no pick left waits as a Job until there is room, so a restart keeps it.
func (s *Searcher) sendGroupAuto(ctx context.Context, id int64, by domain.Actor) error {
	// Read again each time: sent by hand, or the group or Source turned off meanwhile.
	if s.autoOff(ctx) || !groupStillAuto(ctx, s.Store.Read(), id) {
		return nil
	}
	_, err := s.SendGroupRelease(ctx, id, 0, false)
	if full := sourceFull(err); full != nil && s.Queue != nil {
		err = s.queueGroup(ctx, id, by, full.until)
	}
	return err
}

func (s *Searcher) queueGroup(ctx context.Context, id int64, by domain.Actor, at time.Time) error {
	_, _, err := s.Queue.EnqueueAt(ctx, jobs.KindSendGroup, &domain.Subject{Type: "group_release", ID: id}, nil, fmt.Sprintf("send_group:%d:%d", id, at.Unix()), by, at)
	return err
}

// HandleSendGroup sends the followed group Release that waited for room.
func (s *Searcher) HandleSendGroup(ctx context.Context, r *jobs.Run) error {
	if r.Job.Subject == nil || r.Job.Subject.Type != "group_release" {
		return errors.New("send_group needs a group_release subject")
	}
	if s.sourcesOff(r) { // still waiting when Sources are on again
		return s.queueGroup(ctx, r.Job.Subject.ID, jobActor(r), time.Now().UTC().Add(time.Hour))
	}
	if err := s.sendGroupAuto(ctx, r.Job.Subject.ID, jobActor(r)); err != nil {
		log.Printf("sources: warning: could not send followed group release %d: %v", r.Job.Subject.ID, err)
	}
	return nil
}
