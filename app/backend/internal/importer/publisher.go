package importer

// Publisher announces import events.
type Publisher interface {
	Publish(topic string, data any) uint64
}
