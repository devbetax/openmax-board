package common

import (
	"fmt"
)

// Opcodes — константы протокола.
// В Python это атрибуты класса, в Go — const-блок.
const (
	Ping    = 1
	Debug   = 2
	Reconnect = 3
	Log     = 5

	SessionInit = 6
	Profile     = 16

	// Auth
	AuthRequest            = 17
	Auth                   = 18
	Login                  = 19
	Logout                 = 20
	Sync                   = 21
	Config                 = 22
	AuthConfirm            = 23
	AuthCreateTrack        = 112
	AuthCheckPassword      = 113
	AuthLoginCheckPassword = 115
	AuthLoginProfileDelete = 116
	AuthLoginRestorePassword = 101
	AuthValidatePassword   = 107
	AuthValidateHint       = 108
	AuthVerifyEmail        = 109
	AuthCheckEmail         = 110
	AuthSet2FA             = 111
	Auth2FADetails         = 104

	// Assets
	AssetsGet        = 26
	AssetsUpdate     = 27
	AssetsGetByIDs   = 28
	AssetsListModify = 261
	AssetsRemove     = 259
	AssetsMove       = 260
	AssetsAdd        = 29
	PresetAvatars    = 25

	// Contacts
	ContactInfo        = 32
	ContactInfoByPhone = 46
	ContactAdd         = 33
	ContactUpdate      = 34
	ContactPresence    = 35
	ContactList        = 36
	ContactSearch      = 37
	ContactMutual      = 38
	ContactPhotos      = 39
	ContactSort        = 40
	ContactAddByPhone  = 41
	ContactVerify      = 42
	RemoveContactPhoto = 43

	// Chats
	ChatInfo                    = 48 // GET_CHATS_BULK
	ChatHistory                 = 49
	ChatMark                    = 50
	ChatMedia                   = 51
	ChatDelete                  = 52
	ChatList                    = 53
	ChatClear                   = 54
	ChatUpdate                  = 55
	ChatCheckLink               = 56
	ChatJoin                    = 57
	ChatLeave                   = 58
	ChatMembers                 = 59
	PublicSearch                = 60
	ChatOnly                    = 61 
	ChatCreate                  = 63
	ReactionsSettingsGetByChatID = 258
	ChatReactionsSettingsSet    = 257
	ChatSearch                  = 68
	ChatSubscribe               = 75
	ChatMembersUpdate           = 77
	ChatPinSetVisibility        = 86
	ChatActivity            	= 92 // Ошибка ранее - MsgDeleteRange
	ChatComplain                = 117
	ChatHide                    = 196
	ChatSearchCommonParticipants = 198
	ChatBotCommands             = 144
	ChatSuggest                 = 300

	// Messages
	MsgSend                 = 64
	MsgTyping               = 65
	MsgDelete               = 66
	MsgEdit                 = 67
	
	MsgReaction             = 178
	MsgCancelReaction       = 179
	MsgGetReactions         = 180
	MsgGetDetailedReactions = 181
	MsgSharePreview         = 70
	MsgGet                  = 71
	MsgSearchTouch          = 72
	MsgSearch               = 73
	MsgGetStat              = 74
	MsgSendCallback         = 118

	// Video chats
	VideoChatStart            = 76
	VideoChatStartActive      = 78
	VideoChatHistory          = 79
	VideoChatCreateJoinLink   = 84
	VideoChatMembers          = 195

	// Uploads
	PhotoUpload   = 80
	StickerUpload = 81
	VideoUpload   = 82
	VideoPlay     = 83
	FileUpload    = 87
	FileDownload  = 88

	// Прочее
	LinkInfo              = 89
	SessionsInfo          = 96
	SessionsClose         = 97
	PhoneBindRequest      = 98
	PhoneBindConfirm      = 99
	GetInboundCalls       = 103
	ExternalCallback      = 105
	OKToken               = 158
	SuspendBot            = 119
	LocationStop          = 124
	GetLastMentions       = 127
	StickerCreate         = 193
	StickerSuggest        = 194

	// Notifications
	NotifMessage              = 128
	NotifTyping               = 129
	NotifMark                 = 130
	NotifContact              = 131
	NotifPresence             = 132
	NotifConfig               = 134
	NotifChat                 = 135
	NotifAttach               = 136
	NotifCallStart            = 137
	NotifContactSort          = 139
	NotifMsgDeleteRange       = 140
	NotifMsgDelete            = 142
	NotifMsgReactionsChanged  = 155
	NotifMsgYouReacted        = 156
	NotifCallbackAnswer       = 143
	NotifLocation             = 147
	NotifLocationRequest      = 148
	NotifAssetsUpdate         = 150
	NotifDraft                = 152
	NotifDraftDiscard         = 153
	NotifMsgDelayed           = 154
	NotifProfile              = 159
	NotifFolders              = 277
	NotifBanners              = 292

	// Drafts
	DraftSave    = 176
	DraftDiscard = 177

	// Bots
	BotInfo   = 145
	WebAppInitData = 160

	// Complaints
	Complain            = 161
	ComplainReasonsGet  = 162

	// Profile
	ProfileDelete     = 199
	ProfileDeleteTime = 200

	// Folders
	FoldersGet     = 272
	FoldersGetByID = 273
	FoldersUpdate  = 274
	FoldersReorder = 275
	FoldersDelete  = 276

	// Прочее 2
	AuthQRApprove       = 290
	AudioPlay           = 301
	SendVote            = 304
	VotersListByAnswer  = 305
	GetPollUpdates      = 306

	// Эксперимент
	MsgDelivery			= 303
)

type Opcodes struct{}

func NewOpcodes() *Opcodes { return &Opcodes{} }


// OpcodeNames — карта опкод → человекочитаемое имя.
var OpcodeNames = map[uint16]string{
	Ping:     "PING",
	Debug:    "DEBUG",
	Reconnect: "RECONNECT",
	Log:      "LOG",
	SessionInit: "SESSION_INIT",
	Profile:     "PROFILE",

	AuthRequest: "AUTH_REQUEST",
	Auth:        "AUTH",
	Login:       "LOGIN",
	Logout:      "LOGOUT",
	Sync:        "SYNC",
	Config:      "CONFIG",
	AuthConfirm: "AUTH_CONFIRM",
	//AuthCheckScenario: 263,

	AssetsGet:        "ASSETS_GET",
	AssetsUpdate:     "ASSETS_UPDATE",
	AssetsGetByIDs:   "ASSETS_GET_BY_IDS",
	AssetsAdd:        "ASSETS_ADD",
	AssetsRemove:     "ASSETS_REMOVE",
	AssetsMove:       "ASSETS_MOVE",
	AssetsListModify: "ASSETS_LIST_MODIFY",

	ContactInfo:        "CONTACT_INFO",
	ContactInfoByPhone: "CONTACT_INFO_BY_PHONE",
	ContactAdd:         "CONTACT_ADD",
	ContactUpdate:      "CONTACT_UPDATE",
	ContactPresence:    "CONTACT_PRESENCE",
	ContactList:        "CONTACT_LIST",
	ContactAddByPhone:  "CONTACT_CREATE",
	ContactPhotos:      "CONTACT_PHOTOS",
	RemoveContactPhoto: "REMOVE_CONTACT_PHOTO",

	ChatInfo:      "CHAT_INFO",
	ChatOnly:      "CHAT_ONLY",
	ChatHistory:   "CHAT_HISTORY",
	ChatMark:      "CHAT_MARK",
	ChatMedia:     "CHAT_MEDIA",
	ChatDelete:    "CHAT_DELETE",
	ChatList:      "CHAT_LIST", //GET_CHATS
	ChatClear:     "CHAT_CLEAR",
	ChatUpdate:    "CHAT_UPDATE",
	ChatCheckLink: "CHAT_CHECK_LINK",
	ChatJoin:      "CHAT_JOIN",
	ChatLeave:     "CHAT_LEAVE",
	ChatMembers:   "CHAT_MEMBERS",
	PublicSearch:  "PUBLIC_SEARCH",
	ChatCreate:    "CHAT_CREATE",
	ChatSubscribe: "CHAT_SUBSCRIBE",
	ChatActivity:  "CHAT_ACTIVITY",

	MsgSend:                 "MSG_SEND",
	MsgTyping:               "MSG_TYPING",
	MsgDelete:               "MSG_DELETE",
	MsgEdit:                 "MSG_EDIT",
	MsgGet:                  "MSG_GET",
	MsgSearchTouch:          "MSG_SEARCH_TOUCH",
	MsgSearch:               "MSG_SEARCH",
	MsgGetStat:              "MSG_GET_STAT",
	MsgReaction:             "MSG_REACT",
	MsgCancelReaction:       "MSG_CANCEL_REACTION",
	MsgGetReactions:         "MSG_GET_REACTIONS",
	MsgGetDetailedReactions: "MSG_GET_DETAILED_REACTIONS",
	MsgSharePreview:         "MSG_SHARE_PREVIEW",
	MsgSendCallback:         "MSG_SEND_CALLBACK",
	
	VideoChatStart:          "VIDEO_CHAT_START",
	VideoChatHistory:        "VIDEO_CHAT_HISTORY",
	VideoChatCreateJoinLink: "VIDEO_CHAT_CREATE_JOIN_LINK",
	VideoChatMembers:        "VIDEO_CHAT_MEMBERS",

	PhotoUpload:   "PHOTO_UPLOAD",
	StickerUpload: "STICKER_UPLOAD",
	VideoUpload:   "VIDEO_UPLOAD",
	VideoPlay:     "VIDEO_PLAY",
	FileUpload:    "FILE_UPLOAD",
	FileDownload:  "FILE_DOWNLOAD",

	LinkInfo:              "LINK_INFO",
	SessionsInfo:          "SESSIONS_INFO",
	SessionsClose:         "SESSIONS_CLOSE",
	PhoneBindRequest:      "PHONE_BIND_REQUEST",
	PhoneBindConfirm:      "PHONE_BIND_CONFIRM",
	GetInboundCalls:       "GET_INBOUND_CALLS",
	ExternalCallback:      "EXTERNAL_CALLBACK",
	OKToken:               "OK_TOKEN",
	SuspendBot:            "SUSPEND_BOT",
	LocationStop:          "LOCATION_STOP",
	GetLastMentions:       "GET_LAST_MENTIONS",
	StickerCreate:         "STICKER_CREATE",
	StickerSuggest:        "STICKER_SUGGEST",
	ChatComplain:          "CHAT_COMPLAIN",
	ChatHide:              "CHAT_HIDE",
	ChatSearchCommonParticipants: "CHAT_SEARCH_COMMON_PARTICIPANTS",
	ChatBotCommands:       "CHAT_BOT_COMMANDS",
	ChatSuggest:           "CHAT_SUGGEST",
	ChatPinSetVisibility:  "CHAT_PIN_SET_VISIBILITY",

	// Notifications
	NotifMessage:             "NOTIF_MESSAGE",
	NotifTyping:              "NOTIF_TYPING",
	NotifMark:                "NOTIF_MARK",
	NotifContact:             "NOTIF_CONTACT",
	NotifPresence:            "NOTIF_PRESENCE",
	NotifConfig:              "NOTIF_CONFIG",
	NotifChat:                "NOTIF_CHAT",
	NotifAttach:              "NOTIF_ATTACH",
	NotifCallStart:           "NOTIF_VIDEO_CHAT_START",
	NotifContactSort:         "NOTIF_CONTACT_SORT",
	NotifMsgDeleteRange:      "NOTIF_MSG_DELETE_RANGE",
	NotifMsgDelete:           "NOTIF_MSG_DELETE",
	NotifMsgReactionsChanged: "NOTIF_MSG_REACTIONS_CHANGED",
	NotifMsgYouReacted:       "NOTIF_MSG_YOU_REACTED",
	NotifCallbackAnswer:      "NOTIF_CALLBACK_ANSWER",
	NotifLocation:            "NOTIF_LOCATION",
	NotifLocationRequest:     "NOTIF_LOCATION_REQUEST",
	NotifAssetsUpdate:        "NOTIF_ASSETS_UPDATE",
	NotifDraft:               "NOTIF_DRAFT",
	NotifDraftDiscard:        "NOTIF_DRAFT_DISCARD",
	NotifMsgDelayed:          "NOTIF_MSG_DELAYED",
	NotifProfile:             "NOTIF_PROFILE",
	NotifFolders:             "NOTIF_FOLDERS",
	NotifBanners:             "NOTIF_BANNERS",

	DraftSave:    "DRAFT_SAVE",
	DraftDiscard: "DRAFT_DISCARD",

	BotInfo:       "BOT_INFO",
	WebAppInitData: "WEB_APP_INIT_DATA",

	Complain:           "COMPLAIN",
	ComplainReasonsGet: "COMPLAIN_REASONS_GET",

	ProfileDelete:     "PROFILE_DELETE",
	ProfileDeleteTime: "PROFILE_DELETE_TIME",

	FoldersGet:     "FOLDERS_GET",
	FoldersGetByID: "FOLDERS_GET_BY_ID",
	FoldersUpdate:  "FOLDERS_UPDATE",
	FoldersReorder: "FOLDERS_REORDER",
	FoldersDelete:  "FOLDERS_DELETE",

	AuthQRApprove:      "AUTH_QR_APPROVE",
	AudioPlay:          "AUDIO_PLAY",
	SendVote:           "SEND_VOTE",
	VotersListByAnswer: "VOTERS_LIST_BY_ANSWER",
	GetPollUpdates:     "GET_POLL_UPDATES",

	MsgDelivery:     "MSG_DELIVERY",
	

}

// OpcodeName — вернуть имя опкода или "UNKNOWN(n)".
func OpcodeName(opcode uint16) string {
	if name, ok := OpcodeNames[opcode]; ok {
		return name
	}
	return fmt.Sprintf("UNKNOWN(%d)", opcode)
}


