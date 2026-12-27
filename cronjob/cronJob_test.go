package cronjob

import (
	"testing"
	"time"

	"github.com/alireza0/s-ui/service"

	"github.com/robfig/cron/v3"
)

func TestStopWaitsForRunningJob(t *testing.T) {
	c := &CronJob{cron: cron.New(cron.WithChain(jobWrapper(service.NewRuntime(false, 1))))}
	entered, release := make(chan struct{}), make(chan struct{})
	if _, err := c.cron.AddFunc("@every 1s", func() {
		close(entered)
		<-release
	}); err != nil {
		t.Fatal(err)
	}
	c.cron.Start()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(release)
		c.Stop()
		t.Fatal("job did not start")
	}
	done := make(chan struct{})
	go func() {
		c.Stop()
		close(done)
	}()
	select {
	case <-done:
		t.Error("Stop returned with job still running")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Stop did not return after job finished")
	}
}

func TestJobCanRunAgainAfterPanic(t *testing.T) {
	run := service.NewRuntime(false, 1)
	calls := 0
	job := jobWrapper(run)(cron.FuncJob(func() {
		calls++
		if calls == 1 {
			panic("test job failure")
		}
	}))
	job.Run()
	job.Run()
	if calls != 2 {
		t.Fatal("panic permanently disabled the job")
	}
}
