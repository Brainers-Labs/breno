package application

type EventListener struct {
	engine *WorkflowEngine
}

func NewEventListener(engine *WorkflowEngine) *EventListener {
	return &EventListener{engine: engine}
}

func (l *EventListener) Start() {
	// Simple listener mock for G5. In a real system, this attaches to the Event Bus
	// and starts consumption loop.
}
