package common

// Proto — общий интерфейс протоколов (mobile и web).
//
// Все методы возвращают/принимают []byte, потому что протоколы
// могут быть и бинарными (MobileProto), и текстовыми (WebProto).
// Конкретную структуру пакета каждый протокол парсит сам.
type Proto interface {
	// PackPacket упаковывает пакет в байты для отправки.
	// Принимает распакованные поля — каждый протокол сам решает,
	// как их сериализовать.
	PackPacket(ver, cmd uint8, seq, opcode uint16, payload any) ([]byte, error)

	// UnpackPacket распаковывает байты в структуру Packet.
	// Внутри может быть msgpack, JSON, что угодно.
	UnpackPacket(data []byte) (*Packet, error)

	// CmdErr возвращает опкод ошибки для этого протокола.
	CmdErr() uint16
}

