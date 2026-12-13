package l2tp

// tunIO is only a testable packet interface. The panel constructor never opens
// a system TUN; it always supplies a per-session PacketDeviceFactory.
type tunIO interface {
	Read([]byte) (int, error)
	Write([]byte) (int, error)
}
