package worker

type ProgramWorker struct{}

func (ProgramWorker) Start(run func()) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		run()
	}()
	return done
}
