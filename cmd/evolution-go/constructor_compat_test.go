package main_test

import (
	sql "database/sql"
	call_service "github.com/evolution-foundation/evolution-go/pkg/call/service"
	chat_service "github.com/evolution-foundation/evolution-go/pkg/chat/service"
	community_service "github.com/evolution-foundation/evolution-go/pkg/community/service"
	config "github.com/evolution-foundation/evolution-go/pkg/config"
	producer_interfaces "github.com/evolution-foundation/evolution-go/pkg/events/interfaces"
	group_service "github.com/evolution-foundation/evolution-go/pkg/group/service"
	instance_repository "github.com/evolution-foundation/evolution-go/pkg/instance/repository"
	instance_service "github.com/evolution-foundation/evolution-go/pkg/instance/service"
	label_repository "github.com/evolution-foundation/evolution-go/pkg/label/repository"
	label_service "github.com/evolution-foundation/evolution-go/pkg/label/service"
	logger_wrapper "github.com/evolution-foundation/evolution-go/pkg/logger"
	message_repository "github.com/evolution-foundation/evolution-go/pkg/message/repository"
	message_service "github.com/evolution-foundation/evolution-go/pkg/message/service"
	newsletter_service "github.com/evolution-foundation/evolution-go/pkg/newsletter/service"
	sendmessage_service "github.com/evolution-foundation/evolution-go/pkg/sendMessage/service"
	storage_interfaces "github.com/evolution-foundation/evolution-go/pkg/storage/interfaces"
	user_service "github.com/evolution-foundation/evolution-go/pkg/user/service"
	whatsmeow_service "github.com/evolution-foundation/evolution-go/pkg/whatsmeow/service"
	whatsmeow "go.mau.fi/whatsmeow"
)

// These assignments pin the exported service constructors to their 0.7.3 signatures.
var (
	_ func(
		map[string]*whatsmeow.Client,
		whatsmeow_service.WhatsmeowService,
		*logger_wrapper.LoggerManager,
	) call_service.CallService = call_service.NewCallService
	_ func(
		map[string]*whatsmeow.Client,
		whatsmeow_service.WhatsmeowService,
		*logger_wrapper.LoggerManager,
	) chat_service.ChatService = chat_service.NewChatService
	_ func(
		map[string]*whatsmeow.Client,
		whatsmeow_service.WhatsmeowService,
		*logger_wrapper.LoggerManager,
	) community_service.CommunityService = community_service.NewCommunityService
	_ func(
		map[string]*whatsmeow.Client,
		whatsmeow_service.WhatsmeowService,
		*logger_wrapper.LoggerManager,
	) group_service.GroupService = group_service.NewGroupService
	_ func(
		instance_repository.InstanceRepository,
		map[string](chan bool),
		map[string]*whatsmeow.Client,
		whatsmeow_service.WhatsmeowService,
		*config.Config,
		*logger_wrapper.LoggerManager,
	) instance_service.InstanceService = instance_service.NewInstanceService
	_ func(
		map[string]*whatsmeow.Client,
		whatsmeow_service.WhatsmeowService,
		label_repository.LabelRepository,
		*logger_wrapper.LoggerManager,
	) label_service.LabelService = label_service.NewLabelService
	_ func(
		map[string]*whatsmeow.Client,
		message_repository.MessageRepository,
		whatsmeow_service.WhatsmeowService,
		*logger_wrapper.LoggerManager,
	) message_service.MessageService = message_service.NewMessageService
	_ func(
		map[string]*whatsmeow.Client,
		whatsmeow_service.WhatsmeowService,
		*logger_wrapper.LoggerManager,
	) newsletter_service.NewsletterService = newsletter_service.NewNewsletterService
	_ func(
		map[string]*whatsmeow.Client,
		whatsmeow_service.WhatsmeowService,
		*config.Config,
		*logger_wrapper.LoggerManager,
	) sendmessage_service.SendService = sendmessage_service.NewSendService
	_ func(
		map[string]*whatsmeow.Client,
		whatsmeow_service.WhatsmeowService,
		*logger_wrapper.LoggerManager,
	) user_service.UserService = user_service.NewUserService
	_ func(
		instance_repository.InstanceRepository,
		*sql.DB,
		message_repository.MessageRepository,
		label_repository.LabelRepository,
		*config.Config,
		map[string](chan bool),
		map[string]*whatsmeow.Client,
		producer_interfaces.Producer,
		producer_interfaces.Producer,
		producer_interfaces.Producer,
		*sql.DB,
		string,
		storage_interfaces.MediaStorage,
		producer_interfaces.Producer,
		*logger_wrapper.LoggerManager,
	) whatsmeow_service.WhatsmeowService = whatsmeow_service.NewWhatsmeowService
)
