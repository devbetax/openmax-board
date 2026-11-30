package models

import (
	"fmt"
	"strings"
)

//go:generate msgp


// UserAgentModel — аналог UserAgentModel.
type UserAgentModel struct {
	DeviceType     string `json:"deviceType" msg:"deviceType"`
	AppVersion     string `json:"appVersion" msg:"appVersion"`
	OSVersion      string `json:"osVersion" msg:"osVersion"`
	Timezone       string `json:"timezone" msg:"timezone"`
	Release        *int   `json:"release,omitempty" msg:"release,omitempty"`
	Screen         string `json:"screen" msg:"screen"`
	PushDeviceType *string `json:"pushDeviceType,omitempty" msg:"pushDeviceType,omitempty"`
	Arch           *string `json:"arch,omitempty" msg:"arch,omitempty"`
	Locale         string `json:"locale" msg:"locale"`
	BuildNumber    *int   `json:"buildNumber,omitempty" msg:"buildNumber,omitempty"`
	DeviceName     string `json:"deviceName" msg:"deviceName"`
	DeviceLocale   string `json:"deviceLocale" msg:"deviceLocale"`
}

// HelloPayloadModel — аналог HelloPayloadModel.
type HelloPayloadModel struct {
	ClientSessionID *int64         `json:"clientSessionId,omitempty" msg:"clientSessionId,omitempty"`
	MTInstanceID    *string        `json:"mt_instanceid,omitempty" msg:"mt_instanceid,omitempty"`
	UserAgent       UserAgentModel `json:"userAgent" msg:"userAgent"`
	DeviceID        string         `json:"deviceId" msg:"deviceId"`
}

// RequestCodePayloadModel — запрос кода.
type RequestCodePayloadModel struct {
	Phone string `json:"phone" msg:"phone"`
	Type  string `json:"type" msg:"type"`
}

// Validate — аналог field_validator'ов.
func (m *RequestCodePayloadModel) Validate() error {
	normalized := strings.Map(func(r rune) rune {
		if r == '+' || r == '-' || r == ' ' {
			return -1
		}
		return r
	}, m.Phone)
	for _, r := range normalized {
		if r < '0' || r > '9' {
			return fmt.Errorf("phone must be digits")
		}
	}
	if m.Type != "START_AUTH" && m.Type != "RESEND" {
		return fmt.Errorf("type must be valid")
	}
	return nil
}

// VerifyCodePayloadModel
type VerifyCodePayloadModel struct {
	VerifyCode    string `json:"verifyCode" msg:"verifyCode"`
	AuthTokenType string `json:"authTokenType" msg:"authTokenType"`
	Token         string `json:"token" msg:"token"`
}

// LoginPayloadModel
type LoginPayloadModel struct {
	Interactive bool   `json:"interactive" msg:"interactive"`
	Token       string `json:"token" msg:"token"`
	LastLogin    int64  `json:"lastLogin" msg:"lastLogin"`
}

// Полная структура отправляется новыми клиентами (пока используем простую)
/*
type LoginPayloadModel struct {
	BannersSync          int64  `json:"bannersSync" msg:"bannersSync"`
	ChatCacheFingerprint string `json:"chatCacheFingerprint" msg:"chatCacheFingerprint"`
	DraftsSync           int64  `json:"draftsSync" msg:"draftsSync"`
	CallsSync            int64  `json:"callsSync" msg:"callsSync"`
	Exp                  struct {
		ChatsCountGroups string `json:"chatsCountGroups" msg:"chatsCountGroups"`
	} `json:"exp" msg:"exp"`
	Token        string `json:"token" msg:"token"`
	PresenceSync int64  `json:"presenceSync" msg:"presenceSync"`
	ConfigHash   string `json:"configHash" msg:"configHash"`
	ContactsSync int64  `json:"contactsSync" msg:"contactsSync"`
	ChatsSync    int64  `json:"chatsSync" msg:"chatsSync"`
	Interactive  bool   `json:"interactive" msg:"interactive"`
	LastLogin    int64  `json:"lastLogin" msg:"lastLogin"`
}
*/

// PingPayloadModel
type PingPayloadModel struct {
	Interactive *bool `json:"interactive,omitempty" msg:"interactive,omitempty"`
}

// AssetsPayloadModel
type AssetsPayloadModel struct {
	Sync int    `json:"sync" msg:"sync"`
	Type string `json:"type" msg:"type"`
}

// AssetsGetPayloadModel
type AssetsGetPayloadModel struct {
	Type  string  `json:"type" msg:"type"`
	Count int     `json:"count" msg:"count"`
	Query *string `json:"query,omitempty" msg:"query,omitempty"`
}

// AssetsGetByIDsPayloadModel
type AssetsGetByIDsPayloadModel struct {
	Type string `json:"type" msg:"type"`
	IDs  []any  `json:"ids" msg:"ids"`
}

// AssetsAddPayloadModel
type AssetsAddPayloadModel struct {
	Type string `json:"type" msg:"type"`
	ID   *int   `json:"id,omitempty" msg:"id,omitempty"`
}

// AssetsRemovePayloadModel
type AssetsRemovePayloadModel struct {
	Type string `json:"type" msg:"type"`
	IDs  []any  `json:"ids" msg:"ids"`
}

// AssetsMovePayloadModel
type AssetsMovePayloadModel struct {
	ID       int    `json:"id" msg:"id"`
	Type     string `json:"type" msg:"type"`
	Position int    `json:"position" msg:"position"`
}

// AssetsListModifyPayloadModel
type AssetsListModifyPayloadModel struct {
	Type string `json:"type" msg:"type"`
	IDs  []any  `json:"ids" msg:"ids"`
}

// GetCallHistoryPayloadModel
type GetCallHistoryPayloadModel struct {
	Forward bool `json:"forward" msg:"forward"`
	Count   int  `json:"count" msg:"count"`
}

// MessageModel — вложенное сообщение во входящем SendMessage.
type MessageModel struct {
	IsLive      *bool   `json:"isLive,omitempty" msg:"isLive,omitempty"`
	DetectShare *bool   `json:"detectShare,omitempty" msg:"detectShare,omitempty"`
	Elements    []any   `json:"elements,omitempty" msg:"elements,omitempty"`
	Attaches []any   `json:"attaches,omitempty" msg:"attaches,omitempty"`
	CID         *int64  `json:"cid,omitempty" msg:"cid,omitempty"`
	Text        *string `json:"text,omitempty" msg:"text,omitempty"`
}

// SendMessageMessagePayloadModel
type SendMessageMessagePayloadModel struct {
	Text        string  `json:"text" msg:"text"`
	CID         int64   `json:"cid" msg:"cid"`
	Elements    []any   `json:"elements,omitempty" msg:"elements,omitempty"`
	Attaches    []any   `json:"attaches,omitempty" msg:"attaches,omitempty"`
	DetectShare  bool   `json:"detectShare" msg:"detectShare"`
	IsLive  bool   `json:"isLive" msg:"isLive"`	
}

// SendMessagePayloadModel
type SendMessagePayloadModel struct {
	UserID  int64       					`json:"userId" msg:"userId"`
	ChatID  int64       					`json:"chatId" msg:"chatId"`
	Message SendMessageMessagePayloadModel 	`json:"message" msg:"message"`
	Notify  bool         					`json:"notify" msg:"notify"`
}

// EditMessagePayloadModel
type EditMessagePayloadModel struct {
	ChatID  	 int64      	`json:"chatId" msg:"chatId"` 
	MessageID 	 any     		`json:"messageId" msg:"messageId"` // maybe string
	Text         string     	`json:"text" msg:"text"`
	Elements     []any      	`json:"elements" msg:"elements"`
	Attaches  	 []any      	`json:"attaches" msg:"attaches"`
}

// DeleteMessagePayloadModel
type DeleteMessagePayloadModel struct {
	ChatID  	int64       `json:"chatId,omitempty" msg:"chatId,omitempty"`
	MessageIDS  []any   	`json:"messageIds" msg:"messageIds"`
	//ForMe  		bool        `json:"forMe,omitempty" msg:"forMe,omitempty"`
}

// SyncFoldersPayloadModel
type SyncFoldersPayloadModel struct {
	FolderSync int `json:"folderSync" msg:"folderSync"`
}

// CreateFolderPayloadModel
type CreateFolderPayloadModel struct {
	ID      string `json:"id" msg:"id"`
	Title   string `json:"title" msg:"title"`
	Filters []any  `json:"filters" msg:"filters"`
	Include []any  `json:"include" msg:"include"`
}

// ChatInfoPayloadModel
type ChatInfoPayloadModel struct {
	ChatIDs []any `json:"chatIds" msg:"chatIds"`
}

// ChatOnlyPayloadModel
type ChatOnlyPayloadModel struct {
	ChatID int64     `json:"chatId" msg:"chatId"`
}

// ChatActivityPayloadModel
type ChatActivityPayloadModel struct {
	ChatID    int64        `json:"chatId" msg:"chatId"`
	StartTime int64        `json:"startTime" msg:"startTime"`
	EndTime   int64        `json:"endTime" msg:"endTime"`
}

// SearchByPhonePayloadModel
type SearchByPhonePayloadModel struct {
	Phone string `json:"phone" msg:"phone"`
}

// GetCallTokenPayloadModel
type GetCallTokenPayloadModel struct {
	UserID int    `json:"userId" msg:"userId"`
	Value  string `json:"value" msg:"value"`
}

// TypingPayloadModel
type TypingPayloadModel struct {
	ChatID int     `json:"chatId" msg:"chatId"`
	Type   *string `json:"type,omitempty" msg:"type,omitempty"`
}

// SearchUsersPayloadModel
type SearchUsersPayloadModel struct {
	ContactIDs []any `json:"contactIds" msg:"contactIds"`
}

// ComplainReasonsGetPayloadModel
type ComplainReasonsGetPayloadModel struct {
	ComplainSync int `json:"complainSync" msg:"complainSync"`
}

// UpdateProfilePayloadModel
type UpdateProfilePayloadModel struct {
	Description *string `json:"description,omitempty" msg:"description,omitempty"`
	FirstName   *string `json:"firstName,omitempty" msg:"firstName,omitempty"`
	LastName    *string `json:"lastName,omitempty" msg:"lastName,omitempty"`
}

// AuthConfirmRegisterPayloadModel
type AuthConfirmRegisterPayloadModel struct {
	Token     string  `json:"token" msg:"token"`
	FirstName string  `json:"firstName" msg:"firstName"`
	LastName  *string `json:"lastName,omitempty" msg:"lastName,omitempty"`
	TokenType string  `json:"tokenType" msg:"tokenType"`
}

func (m *AuthConfirmRegisterPayloadModel) Validate() error {
	m.FirstName = strings.TrimSpace(m.FirstName)
	if m.FirstName == "" {
		return fmt.Errorf("firstName must not be empty")
	}
	if len(m.FirstName) > 59 {
		return fmt.Errorf("firstName too long")
	}
	if m.LastName != nil {
		trimmed := strings.TrimSpace(*m.LastName)
		if len(trimmed) > 59 {
			return fmt.Errorf("lastName too long")
		}
		m.LastName = &trimmed
	}
	return nil
}

// ChatHistoryPayloadModel
type ChatHistoryPayloadModel struct {
	ChatID       int64  `json:"chatId" msg:"chatId"`
	From         int64  `json:"from" msg:"from"`
	Backward     int64  `json:"backward" msg:"backward"`
	Forward      int64  `json:"forward" msg:"forward"`
	BackwardTime int64  `json:"backwardTime" msg:"backwardTime"`
	ForwardTime  int64  `json:"forwardTime" msg:"forwardTime"`
	GetChat      bool   `json:"getChat" msg:"getChat"`
	GetMessages  bool   `json:"getMessages" msg:"getMessages"`
	Interactive  bool   `json:"interactive" msg:"interactive"`
	ItemType     string `json:"itemType" msg:"itemType"`
}

// ChatSubscribePayloadModel
type ChatSubscribePayloadModel struct {
	ChatID    int64 `json:"chatId" msg:"chatId"`
	Subscribe bool  `json:"subscribe" msg:"subscribe"`
}

// ChatListPayloadModel
type ChatListPayloadModel struct {
	Count    int64 `json:"count" msg:"count"`
	Marker    int64 `json:"marker" msg:"marker"`
}

// ContactListPayloadModel
type ContactListPayloadModel struct {
	Status string `json:"status" msg:"status"`
	Count  *int   `json:"count,omitempty" msg:"count,omitempty"`
}

// ContactPresencePayloadModel
type ContactPresencePayloadModel struct {
	ContactIDs []any `json:"contactIds" msg:"contactIds"`
}

// ContactAddByPhonePayloadModel
type ContactAddByPhonePayloadModel struct {
	Phone     string  `json:"phone" msg:"phone"`
	FirstName string  `json:"firstName" msg:"firstName"`
	LastName  *string `json:"lastName,omitempty" msg:"lastName,omitempty"`
}

// ContactUpdatePayloadModel
type ContactUpdatePayloadModel struct {
	Action    string  `json:"action" msg:"action"`
	ContactID int64   `json:"contactId" msg:"contactId"`
	FirstName *string `json:"firstName,omitempty" msg:"firstName,omitempty"`
	LastName  *string `json:"lastName,omitempty" msg:"lastName,omitempty"`
}

type NotifBannersPayloadModel struct {
	ShowTime   int64            `json:"showTime" msg:"showTime"`
	UpdateTime int64            `json:"updateTime" msg:"updateTime"`
	Banners    []map[string]string `json:"banners" msg:"banners"` // ToDo check this
}

type MessageWire struct {
	ID           any 		 	 `json:"id" msg:"id"`
	CID          int64           `json:"cid" msg:"cid"`
	ChatID       int64           `json:"chatId" msg:"chatId"`
	Time         int64           `json:"time" msg:"time"`
	Type         string        	 `json:"type" msg:"type"`
	Sender       int64         	 `json:"sender" msg:"sender"`
	Text         string          `json:"text" msg:"text"`
	Attaches  []any        	 	 `json:"attaches" msg:"attaches"`
	Elements     []any           `json:"elements" msg:"elements"`
	ReactionInfo EmptyResponse   `json:"reactionInfo" msg:"reactionInfo"`
}

type MessageWireSend struct {
	ID           any 		 	 `json:"id" msg:"id"`
	Time         int64           `json:"time" msg:"time"`
	Text         string          `json:"text" msg:"text"`
	Sender       int64         	 `json:"sender" msg:"sender"`
	Type         string        	 `json:"type" msg:"type"`
	CID          int64           `json:"cid" msg:"cid"`
	Attaches  []any        	 	 `json:"attaches" msg:"attaches"`
	ReactionInfo EmptyResponse   `json:"reactionInfo" msg:"reactionInfo"`
}

type MessageWireEdit struct {
	ID           any 		 	 `json:"id" msg:"id"`
	CID          int64           `json:"cid" msg:"cid"`
	Time         int64           `json:"time" msg:"time"`
	Type         string          `json:"type" msg:"type"`
	Sender       int64           `json:"sender" msg:"sender"`
	Text         string          `json:"text" msg:"text"`
	Attaches  	 []any        	 `json:"attaches" msg:"attaches"`
	Elements     []any           `json:"elements" msg:"elements"`
	ReactionInfo EmptyResponse   `json:"reactionInfo" msg:"reactionInfo"`
	UpdateTime   int64           `json:"updateTime" msg:"updateTime"`
	Status       string          `json:"status" msg:"status"`
	
}

// ---------------------------------------------------------------------------
// Ответы
// ---------------------------------------------------------------------------

// MsgSendResponse — ответ на MSG_SEND.
type MsgSendResponse struct {
	ChatID  int64     		`json:"chatId" msg:"chatId"`
	Message MessageWireSend `json:"message" msg:"message"`
	Unread  int64     		`json:"unread" msg:"unread"`
	Mark    int64     		`json:"mark" msg:"mark"`
}

// MsgEditResponse — ответ на MSG_EDIT.
type MsgEditResponse struct {
	Message MessageWireEdit `json:"message" msg:"message"`
}

// MsgDeleteResponse — ответ на MSG_DELETE.
type MsgDeleteResponse struct {
	ChatID  	int64       `json:"chatId,omitempty" msg:"chatId,omitempty"`
	MessageIDS    []any   	`json:"messageIds" msg:"messageIds"`
}

// ChatHistoryChatResponse — ответ на CHAT_HISTORY.
type ChatHistoryResponse struct {
	Messages []MessageWire  `json:"messages" msg:"messages"`
	Chat     map[string]any `json:"chat,omitempty" msg:"chat,omitempty"`
}

type ConfigResponse struct {
	Hash         		string           			`json:"hash" msg:"hash"`
	Server  			OnemeConfig     			`json:"server" msg:"server"`
	User  				map[string]any 				`json:"user" msg:"user"`
}

type LoginResponse struct {
	Profile  			map[string]any     			`json:"profile" msg:"profile"`
	Chats  				[]ChatResponse 				`json:"chats" msg:"chats"`
	ChatMarker  		int64     					`json:"chatMarker" msg:"chatMarker"`
	//Messages  		[]map[string]any     		`json:"messages" msg:"messages"`
	Contacts  			[]map[string]any 			`json:"contacts" msg:"contacts"`
	Presence  			map[string]map[string]any 	`json:"presence" msg:"presence"`
	Config  			ConfigResponse 				`json:"config" msg:"config"`
	Token  				string 						`json:"token" msg:"token"`
	VideoChatHistory 	bool  						`json:"videoChatHistory" msg:"videoChatHistory"`
	Time         		int64           			`json:"time" msg:"time"`
}

type EmptyResponse struct {

}

type ChatResponse struct {
	ID           				int64 			 			`json:"id" msg:"id"`
	Type  						string     					`json:"type" msg:"type"`
	Status  					string     					`json:"status" msg:"status"`
	Owner  						int64 						`json:"owner" msg:"owner"`
	Participants  				map[int64]int64 			`json:"participants" msg:"participants"`
	LastMessage  				MessageWireSend				`json:"lastMessage" msg:"lastMessage"`
	LastEventTime       		int64           			`json:"lastEventTime" msg:"lastEventTime"`
	LastDelayedUpdateTime   	int64           			`json:"lastDelayedUpdateTime" msg:"lastDelayedUpdateTime"`
	LastFireDelayedErrorTime  	int64           			`json:"lastFireDelayedErrorTime" msg:"lastFireDelayedErrorTime"`
	Created  					int64           			`json:"created" msg:"created"`
	//CreatedTime  				int64           		    `json:"createdTime" msg:"createdTime"`
	CID          				int64           			`json:"cid" msg:"cid"`
	PrevMessageId          		int64           			`json:"prevMessageId" msg:"prevMessageId"`
	JoinTime          			int64           			`json:"joinTime" msg:"joinTime"`
	Modified          			int64           			`json:"modified" msg:"modified"`
}


type ChatListResponse struct {
	Chats  				[]ChatResponse 				`json:"chats" msg:"chats"`
}

type ChatOnlyResponse struct {
	Chat  				ChatResponse 				`json:"chat" msg:"chat"`
}

// ---------------------------------------------------------------------------
// События (opcode Notif*)
// ---------------------------------------------------------------------------

// NotifMessageEvent — событие нового сообщения.
type NotifMessageEvent struct {
	ChatID        int64     	`json:"chatId" msg:"chatId"`
	Message       MessageWire 	`json:"message" msg:"message"`
	PrevMessageID any     	`json:"prevMessageId" msg:"prevMessageId"`
	TTL           bool        	`json:"ttl" msg:"ttl"`
	Unread        int64     	`json:"unread" msg:"unread"`
	Mark          int64     	`json:"mark" msg:"mark"`
}

// NotifMessageEditEvent — событие отредактированного сообщения.
type NotifMessageEditEvent struct {
	ChatID        int64     		`json:"chatId" msg:"chatId"`
	Message       MessageWireEdit 	`json:"message" msg:"message"`
	//PrevMessageID any     		`json:"prevMessageId" msg:"prevMessageId"`
	TTL           bool        		`json:"ttl" msg:"ttl"`
	Unread        int64     		`json:"unread" msg:"unread"`
	Mark          int64     		`json:"mark" msg:"mark"`
}

// NotifMessageDeleteEvent — событие удаления сообщения.
type NotifMessageDeleteEvent struct {
	ChatID  	int64       `json:"chatId" msg:"chatId"`
	MessageIDS  []int64   	`json:"messageIds" msg:"messageIds"`
}

type NotifMessageDeleteEventWeb struct {
	ChatID  	int64       `json:"chatId" msg:"chatId"`
	MessageIDS  []string   	`json:"messageIds" msg:"messageIds"`
}

// NotifTypingEvent — событие «печатает».
type NotifTypingEvent struct {
	ChatID int64 `json:"chatId" msg:"chatId"`
	UserID int64 `json:"userId" msg:"userId"`
	Type   string  `json:"type" msg:"type"`
}

// NotifProfileEvent — событие обновления профиля.
type NotifProfileEvent struct {
	Profile map[string]any `json:"profile" msg:"profile"`
}

// NotifPresenceEvent — событие присутствия.
type NotifPresenceEvent struct {
	UserID   int64        `json:"userId" msg:"userId"`
	Presence map[string]any `json:"presence" msg:"presence"`
	Time     int64        `json:"time" msg:"time"`
}

// NotifMarkEvent — событие прочтения/пометки.
type NotifMarkEvent struct {
	SetAsUnread bool    `json:"setAsUnread" msg:"setAsUnread"`
	ChatID      int64 	`json:"chatId" msg:"chatId"`
	UserID      int64 	`json:"userId" msg:"userId"`
	Mark        int64 	`json:"mark" msg:"mark"`
}

// ---------------------------------------------------------------------------
// Другое - постепенно выносим из динамических карт
// ---------------------------------------------------------------------------

// Session
type SessionResponse struct {
	CallsSeed      				int64 					`json:"callsSeed" msg:"callsSeed"`
	Location      				string 					`json:"location" msg:"location"`
	AppUpdateType   			int 					`json:"app-update-type" msg:"app-update-type"`
	RegCountryCodesList			[]string  				`json:"reg-country-code" msg:"reg-country-code"`
	PhoneAutoCompleteEnabled 	bool    				`json:"phone-auto-complete-enabled" msg:"phone-auto-complete-enabled"`
	QrCodeEnabled 				bool    				`json:"qr-auth-enabled" msg:"qr-auth-enabled"`
	Lang 						bool    				`json:"lang" msg:"lang"`
}

// Error

type BaseError struct {
	LocalizedMessage      	string 					`json:"localizedMessage" msg:"localizedMessage"`
	Error      				string 					`json:"error" msg:"error"`
	Message      			string 					`json:"message" msg:"message"`
	Title      				string 					`json:"title" msg:"title"`
}


// Configs

// OnemeConfig
type OnemeConfig struct {
	AccountNicknameEnabled bool `json:"account-nickname-enabled" msg:"account-nickname-enabled"`
	AccountRemovalEnabled  bool `json:"account-removal-enabled" msg:"account-removal-enabled"`
	AnrConfig              struct {
		Enabled bool `json:"enabled" msg:"enabled"`
		Timeout struct {
			Low  int `json:"low" msg:"low"`
			Avg  int `json:"avg" msg:"avg"`
			High int `json:"high" msg:"high"`
		} `json:"timeout" msg:"timeout"`
	} `json:"anr-config" msg:"anr-config"`
	AppearanceMultiThemeScreenEnabled bool     `json:"appearance-multi-theme-screen-enabled" msg:"appearance-multi-theme-screen-enabled"`
	AudioTranscriptionLocales         []any    `json:"audio-transcription-locales" msg:"audio-transcription-locales"`
	AvailableComplaints               []string `json:"available-complaints" msg:"available-complaints"`
	AvatarsScreenEnabled              bool     `json:"avatars-screen-enabled" msg:"avatars-screen-enabled"`
	BadNetworIndicatorConfig          struct {
		SignalingConfig struct {
			DcReportNetworkStatEnabled bool `json:"dcReportNetworkStatEnabled" msg:"dcReportNetworkStatEnabled"`
		} `json:"signalingConfig" msg:"signalingConfig"`
	} `json:"bad-networ-indicator-config" msg:"bad-networ-indicator-config"`
	BotsChannelAdding       bool `json:"bots-channel-adding" msg:"bots-channel-adding"`
	CacheMsgPreprocess      bool `json:"cache-msg-preprocess" msg:"cache-msg-preprocess"`
	CallIncomingAb          int  `json:"call-incoming-ab" msg:"call-incoming-ab"`
	CallPermissionsInterval int  `json:"call-permissions-interval" msg:"call-permissions-interval"`
	CallPinchToZoom         bool `json:"call-pinch-to-zoom" msg:"call-pinch-to-zoom"`
	CallRate                struct {
		Limit    int `json:"limit" msg:"limit"`
		SdkLimit int `json:"sdk-limit" msg:"sdk-limit"`
		Duration int `json:"duration" msg:"duration"`
		Delay    int `json:"delay" msg:"delay"`
	} `json:"call-rate" msg:"call-rate"`
	CallDontUseVpnForRtp           bool   `json:"callDontUseVpnForRtp" msg:"callDontUseVpnForRtp"`
	CallEnableIceRenomination      bool   `json:"callEnableIceRenomination" msg:"callEnableIceRenomination"`
	CallsEndpoint                  string `json:"calls-endpoint" msg:"calls-endpoint"`
	CallsSdkAmSpeakerFix           bool   `json:"calls-sdk-am-speaker-fix" msg:"calls-sdk-am-speaker-fix"`
	CallsSdkAudioDynamicRedundancy struct {
		Mab int  `json:"mab" msg:"mab"`
		Dsb int  `json:"dsb" msg:"dsb"`
		Nl  bool `json:"nl" msg:"nl"`
		Df  bool `json:"df" msg:"df"`
		Dlb bool `json:"dlb" msg:"dlb"`
	} `json:"calls-sdk-audio-dynamic-redundancy" msg:"calls-sdk-audio-dynamic-redundancy"`
	CallsSdkEnableNohost  bool `json:"calls-sdk-enable-nohost" msg:"calls-sdk-enable-nohost"`
	CallsSdkIncallStat    bool `json:"calls-sdk-incall-stat" msg:"calls-sdk-incall-stat"`
	CallsSdkLinearOpusBwe bool `json:"calls-sdk-linear-opus-bwe" msg:"calls-sdk-linear-opus-bwe"`
	CallsSdkMapping       struct {
		Off bool `json:"off" msg:"off"`
	} `json:"calls-sdk-mapping" msg:"calls-sdk-mapping"`
	CallsSdkRemoveNonopusAudiocodecs  bool `json:"calls-sdk-remove-nonopus-audiocodecs" msg:"calls-sdk-remove-nonopus-audiocodecs"`
	CallsUseCallEndReasonFix          bool `json:"calls-use-call-end-reason-fix" msg:"calls-use-call-end-reason-fix"`
	CallsUseWsURLValidation           bool `json:"calls-use-ws-url-validation" msg:"calls-use-ws-url-validation"`
	Cfs                               bool `json:"cfs" msg:"cfs"`
	ChannelsComplaintEnabled          bool `json:"channels-complaint-enabled" msg:"channels-complaint-enabled"`
	ChannelsEnabled                   bool `json:"channels-enabled" msg:"channels-enabled"`
	ChannelsSearchSubscribersVisible  bool `json:"channels-search-subscribers-visible" msg:"channels-search-subscribers-visible"`
	ChatComplaintEnabled              bool `json:"chat-complaint-enabled" msg:"chat-complaint-enabled"`
	ChatGifAutoplayEnabled            bool `json:"chat-gif-autoplay-enabled" msg:"chat-gif-autoplay-enabled"`
	ChatHistoryNotifMsgStrategy       int  `json:"chat-history-notif-msg-strategy" msg:"chat-history-notif-msg-strategy"`
	ChatHistoryPersist                bool `json:"chat-history-persist" msg:"chat-history-persist"`
	ChatHistoryWarmOpts               int  `json:"chat-history-warm-opts" msg:"chat-history-warm-opts"`
	ChatInviteLinkPermissionsEnabled  bool `json:"chat-invite-link-permissions-enabled" msg:"chat-invite-link-permissions-enabled"`
	ChatMediaScrollableCaptionEnabled bool `json:"chat-media-scrollable-caption-enabled" msg:"chat-media-scrollable-caption-enabled"`
	ChatVideoAutoplayEnabled          bool `json:"chat-video-autoplay-enabled" msg:"chat-video-autoplay-enabled"`
	ChatVideoCallButton               bool `json:"chat-video-call-button" msg:"chat-video-call-button"`
	ChatlistSubtitleVer               int  `json:"chatlist-subtitle-ver" msg:"chatlist-subtitle-ver"`
	ChatsFolderEnabled                bool `json:"chats-folder-enabled" msg:"chats-folder-enabled"`
	ChatsPageSize                     int  `json:"chats-page-size" msg:"chats-page-size"`
	ChatsPreloadPeriod                int  `json:"chats-preload-period" msg:"chats-preload-period"`
	CisEnabled                        bool `json:"cis-enabled" msg:"cis-enabled"`
	ContactAddBottomSheet             bool `json:"contact-add-bottom-sheet" msg:"contact-add-bottom-sheet"`
	Creation2FaConfig                 struct {
		PassMinLen int  `json:"pass_min_len" msg:"pass_min_len"`
		PassMaxLen int  `json:"pass_max_len" msg:"pass_max_len"`
		HintMaxLen int  `json:"hint_max_len" msg:"hint_max_len"`
		Enabled    bool `json:"enabled" msg:"enabled"`
	} `json:"creation-2fa-config" msg:"creation-2fa-config"`
	DebugProfileInfo         bool `json:"debug-profile-info" msg:"debug-profile-info"`
	DefaultReactionsSettings struct {
		IsActive    bool  `json:"isActive" msg:"isActive"`
		Count       int   `json:"count" msg:"count"`
		Included    bool  `json:"included" msg:"included"`
		ReactionIds []any `json:"reactionIds" msg:"reactionIds"`
	} `json:"default-reactions-settings" msg:"default-reactions-settings"`
	DeleteMsgFysLargeChatDisabled bool `json:"delete-msg-fys-large-chat-disabled" msg:"delete-msg-fys-large-chat-disabled"`
	Devnull                       struct {
		Opcode     bool `json:"opcode" msg:"opcode"`
		UploadHang bool `json:"upload_hang" msg:"upload_hang"`
	} `json:"devnull" msg:"devnull"`
	DisconnectTimeout               int      `json:"disconnect-timeout" msg:"disconnect-timeout"`
	DoubleTapReaction               string   `json:"double-tap-reaction" msg:"double-tap-reaction"`
	DoubleTapReactionEnabled        bool     `json:"double-tap-reaction-enabled" msg:"double-tap-reaction-enabled"`
	DraftsSyncEnabled               bool     `json:"drafts-sync-enabled" msg:"drafts-sync-enabled"`
	EditChatTypeScreenEnabled       bool     `json:"edit-chat-type-screen-enabled" msg:"edit-chat-type-screen-enabled"`
	EditTimeout                     int      `json:"edit-timeout" msg:"edit-timeout"`
	EnableFiltersForFolders         bool     `json:"enable-filters-for-folders" msg:"enable-filters-for-folders"`
	EnableUnknownContactBottomSheet int      `json:"enable-unknown-contact-bottom-sheet" msg:"enable-unknown-contact-bottom-sheet"`
	FakeChats                       bool     `json:"fake-chats" msg:"fake-chats"`
	FamilyProtectionBotid           int64    `json:"family-protection-botid" msg:"family-protection-botid"`
	February2326Theme               bool     `json:"february-23-26-theme" msg:"february-23-26-theme"`
	FilePreview                     bool     `json:"file-preview" msg:"file-preview"`
	FileUploadEnabled               bool     `json:"file-upload-enabled" msg:"file-upload-enabled"`
	FileUploadMaxSize               int64    `json:"file-upload-max-size" msg:"file-upload-max-size"`
	FileUploadUnsupportedTypes      []string `json:"file-upload-unsupported-types" msg:"file-upload-unsupported-types"`
	ForcePlayEmbed                  bool     `json:"force-play-embed" msg:"force-play-embed"`
	GcFromP2P                       bool     `json:"gc-from-p2p" msg:"gc-from-p2p"`
	Gce                             bool     `json:"gce" msg:"gce"`
	GroupCallPartLimit              int      `json:"group-call-part-limit" msg:"group-call-part-limit"`
	Grse                            bool     `json:"grse" msg:"grse"`
	Gsse                            bool     `json:"gsse" msg:"gsse"`
	HideIncomingCallNotif           bool     `json:"hide-incoming-call-notif" msg:"hide-incoming-call-notif"`
	HostReachability                bool     `json:"host-reachability" msg:"host-reachability"`
	ImageHeight                     int      `json:"image-height" msg:"image-height"`
	ImageQuality                    float64  `json:"image-quality" msg:"image-quality"`
	ImageSize                       int64    `json:"image-size" msg:"image-size"`
	ImageWidth                      int      `json:"image-width" msg:"image-width"`
	InAppReviewTriggers             int      `json:"in-app-review-triggers" msg:"in-app-review-triggers"`
	InformerEnabled                 bool     `json:"informer-enabled" msg:"informer-enabled"`
	InlineEvPlayer                  bool     `json:"inline-ev-player" msg:"inline-ev-player"`
	InvalidateDbMsgException        bool     `json:"invalidate-db-msg-exception" msg:"invalidate-db-msg-exception"`
	InviteFriendsSheetFrequency     []int    `json:"invite-friends-sheet-frequency" msg:"invite-friends-sheet-frequency"`
	InviteLink                      string   `json:"invite-link" msg:"invite-link"`
	InviteLong                      string   `json:"invite-long" msg:"invite-long"`
	InviteShort                     string   `json:"invite-short" msg:"invite-short"`
	JoinRequests                    bool     `json:"join-requests" msg:"join-requests"`
	JsDownloadDelegate              bool     `json:"js-download-delegate" msg:"js-download-delegate"`
	KeepConnection                  int      `json:"keep-connection" msg:"keep-connection"`
	LebedevThemeEnabled             bool     `json:"lebedev-theme-enabled" msg:"lebedev-theme-enabled"`
	Lgce                            bool     `json:"lgce" msg:"lgce"`
	MarkdownEnabled                 bool     `json:"markdown-enabled" msg:"markdown-enabled"`
	MarkdownMenu                    int      `json:"markdown-menu" msg:"markdown-menu"`
	MaxAudioLength                  int      `json:"max-audio-length" msg:"max-audio-length"`
	MaxDescriptionLength            int      `json:"max-description-length" msg:"max-description-length"`
	MaxFavoriteChats                int      `json:"max-favorite-chats" msg:"max-favorite-chats"`
	MaxFavoriteStickerSets          int      `json:"max-favorite-sticker-sets" msg:"max-favorite-sticker-sets"`
	MaxFavoriteStickers             int      `json:"max-favorite-stickers" msg:"max-favorite-stickers"`
	MaxMsgLength                    int      `json:"max-msg-length" msg:"max-msg-length"`
	MaxParticipants                 int      `json:"max-participants" msg:"max-participants"`
	MaxReadmarks                    int      `json:"max-readmarks" msg:"max-readmarks"`
	MaxThemeLength                  int      `json:"max-theme-length" msg:"max-theme-length"`
	MaxVideoDurationDownload        int      `json:"max-video-duration-download" msg:"max-video-duration-download"`
	MaxVideoMessageLength           int      `json:"max-video-message-length" msg:"max-video-message-length"`
	MediaOrder                      int      `json:"media-order" msg:"media-order"`
	MediaPlaylistEnabled            bool     `json:"media-playlist-enabled" msg:"media-playlist-enabled"`
	MediaTransform                  struct {
		Enabled      bool `json:"enabled" msg:"enabled"`
		HdrEnabled   bool `json:"hdr_enabled" msg:"hdr_enabled"`
		HevcEnabled  bool `json:"hevc_enabled" msg:"hevc_enabled"`
		MaxEncFrames struct {
			Low  int `json:"low" msg:"low"`
			Avg  int `json:"avg" msg:"avg"`
			High int `json:"high" msg:"high"`
		} `json:"max_enc_frames" msg:"max_enc_frames"`
	} `json:"media-transform" msg:"media-transform"`
	MediaViewerRotationEnabled             bool  `json:"media-viewer-rotation-enabled" msg:"media-viewer-rotation-enabled"`
	MediaViewerVideoCollageEnabled         bool  `json:"media-viewer-video-collage-enabled" msg:"media-viewer-video-collage-enabled"`
	MentionsEnabled                        bool  `json:"mentions-enabled" msg:"mentions-enabled"`
	MentionsEntityNamesLimit               int   `json:"mentions_entity_names_limit" msg:"mentions_entity_names_limit"`
	MigrateUnsafeWarn                      bool  `json:"migrate-unsafe-warn" msg:"migrate-unsafe-warn"`
	MinImageSideSize                       int   `json:"min-image-side-size" msg:"min-image-side-size"`
	MiuiMenuEnabled                        bool  `json:"miui-menu-enabled" msg:"miui-menu-enabled"`
	MoneyTransferBotid                     int64 `json:"money-transfer-botid" msg:"money-transfer-botid"`
	MoscowThemeEnabled                     bool  `json:"moscow-theme-enabled" msg:"moscow-theme-enabled"`
	MsgGetReactionsPageSize                int   `json:"msg-get-reactions-page-size" msg:"msg-get-reactions-page-size"`
	MusicFilesEnabled                      bool  `json:"music-files-enabled" msg:"music-files-enabled"`
	MytrackerEnabled                       bool  `json:"mytracker-enabled" msg:"mytracker-enabled"`
	NetClientDNSEnabled                    bool  `json:"net-client-dns-enabled" msg:"net-client-dns-enabled"`
	NetSessionSuppressBadDisconnectedState bool  `json:"net-session-suppress-bad-disconnected-state" msg:"net-session-suppress-bad-disconnected-state"`
	NetStatConfig                          []int `json:"net-stat-config" msg:"net-stat-config"`
	NewAdminPermissions                    bool  `json:"new-admin-permissions" msg:"new-admin-permissions"`
	NewLogoutLogic                         bool  `json:"new-logout-logic" msg:"new-logout-logic"`
	NewMediaUploadUI                       bool  `json:"new-media-upload-ui" msg:"new-media-upload-ui"`
	NewMediaViewerEnabled                  bool  `json:"new-media-viewer-enabled" msg:"new-media-viewer-enabled"`
	NewSettingsStorageScreenEnabled        bool  `json:"new-settings-storage-screen-enabled" msg:"new-settings-storage-screen-enabled"`
	NewWidthTextBubblesMob                 bool  `json:"new-width-text-bubbles-mob" msg:"new-width-text-bubbles-mob"`
	NewYearTheme2026                       bool  `json:"new-year-theme-2026" msg:"new-year-theme-2026"`
	NickMaxLength                          int   `json:"nick-max-length" msg:"nick-max-length"`
	NickMinLength                          int   `json:"nick-min-length" msg:"nick-min-length"`
	OfficialOrg                            bool  `json:"official-org" msg:"official-org"`
	OneVideoFailover                       bool  `json:"one-video-failover" msg:"one-video-failover"`
	OneVideoPlayer                         bool  `json:"one-video-player" msg:"one-video-player"`
	OneVideoUploader                       bool  `json:"one-video-uploader" msg:"one-video-uploader"`
	OneVideoUploaderAudio                  bool  `json:"one-video-uploader-audio" msg:"one-video-uploader-audio"`
	OneVideoUploaderProgressFix            bool  `json:"one-video-uploader-progress-fix" msg:"one-video-uploader-progress-fix"`
	PerfEvents                             struct {
		StartupReport int `json:"startup_report" msg:"startup_report"`
		WebApp        int `json:"web_app" msg:"web_app"`
	} `json:"perf-events" msg:"perf-events"`
	PlayerLoadControl struct {
		MpAutoplayEnabled     bool `json:"mp_autoplay_enabled" msg:"mp_autoplay_enabled"`
		TimeOverSize          bool `json:"time_over_size" msg:"time_over_size"`
		BufferAfterRebufferMs int  `json:"buffer_after_rebuffer_ms" msg:"buffer_after_rebuffer_ms"`
		BufferMs              int  `json:"buffer_ms" msg:"buffer_ms"`
		MaxBufferMs           int  `json:"max_buffer_ms" msg:"max_buffer_ms"`
		MinBufferMs           int  `json:"min_buffer_ms" msg:"min_buffer_ms"`
		UseMinSizeLc          bool `json:"use_min_size_lc" msg:"use_min_size_lc"`
		MinSizeLcFmtMisSf     int  `json:"min_size_lc_fmt_mis_sf" msg:"min_size_lc_fmt_mis_sf"`
	} `json:"player-load-control" msg:"player-load-control"`
	ProgressDiffForNotify    int      `json:"progress-diff-for-notify" msg:"progress-diff-for-notify"`
	PushDelivery             bool     `json:"push-delivery" msg:"push-delivery"`
	QrAuthEnabled            bool     `json:"qr-auth-enabled" msg:"qr-auth-enabled"`
	QuotesEnabled            bool     `json:"quotes-enabled" msg:"quotes-enabled"`
	ReactErrors              []string `json:"react-errors" msg:"react-errors"`
	ReactPermission          int      `json:"react-permission" msg:"react-permission"`
	ReactionsEnabled         bool     `json:"reactions-enabled" msg:"reactions-enabled"`
	ReactionsMax             int      `json:"reactions-max" msg:"reactions-max"`
	ReactionsMenu            []string `json:"reactions-menu" msg:"reactions-menu"`
	ReactionsSettingsEnabled bool     `json:"reactions-settings-enabled" msg:"reactions-settings-enabled"`
	ReconnectCallRingtone    bool     `json:"reconnect-call-ringtone" msg:"reconnect-call-ringtone"`
	RingtoneAmMode           bool     `json:"ringtone-am-mode" msg:"ringtone-am-mode"`
	SavedMessagesAliases     []string `json:"saved-messages-aliases" msg:"saved-messages-aliases"`
	ScheduledMessagesEnabled bool     `json:"scheduled-messages-enabled" msg:"scheduled-messages-enabled"`
	ScheduledPostsEnabled    bool     `json:"scheduled-posts-enabled" msg:"scheduled-posts-enabled"`
	SearchWebappsShowcase    struct {
		Items []any `json:"items" msg:"items"`
	} `json:"search-webapps-showcase" msg:"search-webapps-showcase"`
	SendLocationEnabled            bool     `json:"send-location-enabled" msg:"send-location-enabled"`
	SendLogsIntervalSec            int      `json:"send-logs-interval-sec" msg:"send-logs-interval-sec"`
	ServerSideComplainsEnabled     bool     `json:"server-side-complains-enabled" msg:"server-side-complains-enabled"`
	SetAudioDevice                 bool     `json:"set-audio-device" msg:"set-audio-device"`
	SetUnreadTimeout               int      `json:"set-unread-timeout" msg:"set-unread-timeout"`
	SettingsEntryBanners           []any    `json:"settings-entry-banners" msg:"settings-entry-banners"`
	ShowReactionsOnMultiselect     bool     `json:"show-reactions-on-multiselect" msg:"show-reactions-on-multiselect"`
	ShowWarningLinks               bool     `json:"show-warning-links" msg:"show-warning-links"`
	SpeedyUpload                   bool     `json:"speedy-upload" msg:"speedy-upload"`
	SpeedyVoiceMessages            bool     `json:"speedy-voice-messages" msg:"speedy-voice-messages"`
	Sse                            bool     `json:"sse" msg:"sse"`
	StatSessionBackgroundThreshold int      `json:"stat-session-background-threshold" msg:"stat-session-background-threshold"`
	StickerSuggestion              []string `json:"sticker-suggestion" msg:"sticker-suggestion"`
	StickersControllerSuspend      bool     `json:"stickers-controller-suspend" msg:"stickers-controller-suspend"`
	StickersDbBatch                bool     `json:"stickers-db-batch" msg:"stickers-db-batch"`
	StreamableMp4                  bool     `json:"streamable-mp4" msg:"streamable-mp4"`
	Stub                           string   `json:"stub" msg:"stub"`
	SuspendVideoConverter          bool     `json:"suspend-video-converter" msg:"suspend-video-converter"`
	SystemDefaultRingtoneOpt       bool     `json:"system-default-ringtone-opt" msg:"system-default-ringtone-opt"`
	TransferBotid                  int64    `json:"transfer-botid" msg:"transfer-botid"`
	TypingEnabledFILE              bool     `json:"typing-enabled-FILE" msg:"typing-enabled-FILE"`
	UniqueFavorites                bool     `json:"unique-favorites" msg:"unique-favorites"`
	UnsafeFilesAlert               bool     `json:"unsafe-files-alert" msg:"unsafe-files-alert"`
	UploadReusability              bool     `json:"upload-reusability" msg:"upload-reusability"`
	UploadRxNoBlocking             bool     `json:"upload-rx-no-blocking" msg:"upload-rx-no-blocking"`
	UserDebugReport                int64    `json:"user-debug-report" msg:"user-debug-report"`
	VideoMsgChannelsEnabled        bool     `json:"video-msg-channels-enabled" msg:"video-msg-channels-enabled"`
	VideoMsgConfig                 struct {
		Duration     int `json:"duration" msg:"duration"`
		Quality      int `json:"quality" msg:"quality"`
		MinFrameRate int `json:"min_frame_rate" msg:"min_frame_rate"`
		MaxFrameRate int `json:"max_frame_rate" msg:"max_frame_rate"`
	} `json:"video-msg-config" msg:"video-msg-config"`
	VideoMsgEnabled       bool  `json:"video-msg-enabled" msg:"video-msg-enabled"`
	VideoTranscodingClass []int `json:"video-transcoding-class" msg:"video-transcoding-class"`
	ViewsCountEnabled     bool  `json:"views-count-enabled" msg:"views-count-enabled"`
	WatchdogConfig        struct {
		Enabled bool `json:"enabled" msg:"enabled"`
		Stuck   int  `json:"stuck" msg:"stuck"`
		Hang    int  `json:"hang" msg:"hang"`
	} `json:"watchdog-config" msg:"watchdog-config"`
	WebappExc           []any `json:"webapp-exc" msg:"webapp-exc"`
	WebappPushOpen      bool  `json:"webapp-push-open" msg:"webapp-push-open"`
	WebviewCacheEnabled bool  `json:"webview-cache-enabled" msg:"webview-cache-enabled"`
	WelcomeStickerIds   []any `json:"welcome-sticker-ids" msg:"welcome-sticker-ids"`
	WhiteListLinks      []any `json:"white-list-links" msg:"white-list-links"`
	WmAnalyticsEnabled  bool  `json:"wm-analytics-enabled" msg:"wm-analytics-enabled"`
	WmWorkersLimit      int   `json:"wm-workers-limit" msg:"wm-workers-limit"`
	Wud                 bool  `json:"wud" msg:"wud"`
	YMap                struct {
		Tile      string `json:"tile" msg:"tile"`
		Geocoder  string `json:"geocoder" msg:"geocoder"`
		Static    string `json:"static" msg:"static"`
		LogoLight string `json:"logoLight" msg:"logoLight"`
		LogoDark  string `json:"logoDark" msg:"logoDark"`
	} `json:"y-map" msg:"y-map"`
	HasPhone bool `json:"has-phone" msg:"has-phone"`
}

type AssetsUpdateSection struct {
	ID      				string 					`json:"id" msg:"id"`
	Type      				string 					`json:"type" msg:"type"`
	Stickers      			[]any 		`json:"stickers" msg:"stickers"`
	StickerSets      		[]any 		`json:"stickerSets" msg:"stickerSets"`
	RecentsList      		[]any 		`json:"recentsList" msg:"recentsList"`
	Marker      			*string 				`json:"marker,omitempty" msg:"marker,omitempty"`
}

type AssetsUpdateResponse struct {
	Sync      					int64 						`json:"sync" msg:"sync"`
	StickerSetsUpdates  		[]any 			`json:"stickerSetsUpdates" msg:"stickerSetsUpdates"`
	StickersUpdates  			[]any 			`json:"stickersUpdates" msg:"stickersUpdates"`
	StickersOrder      			[]string 					`json:"stickersOrder" msg:"stickersOrder"`
	Sections  					[]AssetsUpdateSection 		`json:"sections" msg:"sections"`
}


