package context

import (
	"github.com/JorgeIba/Hurion/app/dispatcher"
	"github.com/bwmarrin/discordgo"
)

type ProblemInteractionController interface {
	HandleRemoveProblemInteraction(*discordgo.InteractionCreate)
	HandleConfirmProblemRemovalInteraction(*discordgo.InteractionCreate)
	HandleCancelProblemRemovalInteraction(*discordgo.InteractionCreate)
	HandleEditProblemBatchInteraction(*discordgo.InteractionCreate)
	HandleEditProblemBatchModalSubmitInteraction(*discordgo.InteractionCreate)
	HandleConfirmProblemEditBatchInteraction(*discordgo.InteractionCreate)
	HandleCancelProblemEditBatchInteraction(*discordgo.InteractionCreate)
	HandleEditProblemInteraction(*discordgo.InteractionCreate)
	HandleEditProblemModalSubmitInteraction(*discordgo.InteractionCreate)
	HandleAddProblemInteraction(*discordgo.InteractionCreate)
	HandleCreateProblemModalSubmitInteraction(*discordgo.InteractionCreate)
	HandleAddProblemBatchInteraction(*discordgo.InteractionCreate)
	HandleCreateProblemBatchModalSubmitInteraction(*discordgo.InteractionCreate)
	HandleConfirmProblemBatchInteraction(*discordgo.InteractionCreate)
	HandleCancelProblemBatchInteraction(*discordgo.InteractionCreate)
}

type ACInteractionController interface {
	HandleRemoveACInteraction(*discordgo.InteractionCreate)
	HandleProposeACInteraction(*discordgo.InteractionCreate)
	HandleAddACBatchInteraction(*discordgo.InteractionCreate)
	HandleCreateACBatchModalSubmitInteraction(*discordgo.InteractionCreate)
	HandleConfirmACBatchInteraction(*discordgo.InteractionCreate)
	HandleCancelACBatchInteraction(*discordgo.InteractionCreate)
	HandleApproveACProposalInteraction(*discordgo.InteractionCreate)
	HandleRejectACProposalInteraction(*discordgo.InteractionCreate)
}

type JudgeInteractionController interface {
	HandleLinkInteraction(*discordgo.InteractionCreate)
	HandleVerifyLinkInteraction(*discordgo.InteractionCreate)
	HandleUnlinkInteraction(*discordgo.InteractionCreate)
	HandleWhoisInteraction(*discordgo.InteractionCreate)
}

type AutocompleteController interface {
	HandleProblems(*discordgo.InteractionCreate)
}

type InteractionContext struct {
	Interaction            *discordgo.InteractionCreate
	Dispatcher             dispatcher.InteractionResponder
	ProblemController      ProblemInteractionController
	ACController           ACInteractionController
	JudgeController        JudgeInteractionController
	AutocompleteController AutocompleteController
}
