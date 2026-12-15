// Code generated from ./Neva.g4 by ANTLR 4.13.2. DO NOT EDIT.

package parsing // Neva
import "github.com/antlr4-go/antlr/v4"

// BaseNevaListener is a complete listener for a parse tree produced by NevaParser.
type BaseNevaListener struct{}

var _ NevaListener = &BaseNevaListener{}

// VisitTerminal is called when a terminal node is visited.
func (s *BaseNevaListener) VisitTerminal(node antlr.TerminalNode) {}

// VisitErrorNode is called when an error node is visited.
func (s *BaseNevaListener) VisitErrorNode(node antlr.ErrorNode) {}

// EnterEveryRule is called when any rule is entered.
func (s *BaseNevaListener) EnterEveryRule(ctx antlr.ParserRuleContext) {}

// ExitEveryRule is called when any rule is exited.
func (s *BaseNevaListener) ExitEveryRule(ctx antlr.ParserRuleContext) {}

// EnterProg is called when production prog is entered.
func (s *BaseNevaListener) EnterProg(ctx *ProgContext) {}

// ExitProg is called when production prog is exited.
func (s *BaseNevaListener) ExitProg(ctx *ProgContext) {}

// EnterStmt is called when production stmt is entered.
func (s *BaseNevaListener) EnterStmt(ctx *StmtContext) {}

// ExitStmt is called when production stmt is exited.
func (s *BaseNevaListener) ExitStmt(ctx *StmtContext) {}

// EnterCompilerDirectives is called when production compilerDirectives is entered.
func (s *BaseNevaListener) EnterCompilerDirectives(ctx *CompilerDirectivesContext) {}

// ExitCompilerDirectives is called when production compilerDirectives is exited.
func (s *BaseNevaListener) ExitCompilerDirectives(ctx *CompilerDirectivesContext) {}

// EnterCompilerDirective is called when production compilerDirective is entered.
func (s *BaseNevaListener) EnterCompilerDirective(ctx *CompilerDirectiveContext) {}

// ExitCompilerDirective is called when production compilerDirective is exited.
func (s *BaseNevaListener) ExitCompilerDirective(ctx *CompilerDirectiveContext) {}

// EnterCompilerDirectiveArg is called when production compilerDirectiveArg is entered.
func (s *BaseNevaListener) EnterCompilerDirectiveArg(ctx *CompilerDirectiveArgContext) {}

// ExitCompilerDirectiveArg is called when production compilerDirectiveArg is exited.
func (s *BaseNevaListener) ExitCompilerDirectiveArg(ctx *CompilerDirectiveArgContext) {}

// EnterImportStmt is called when production importStmt is entered.
func (s *BaseNevaListener) EnterImportStmt(ctx *ImportStmtContext) {}

// ExitImportStmt is called when production importStmt is exited.
func (s *BaseNevaListener) ExitImportStmt(ctx *ImportStmtContext) {}

// EnterImportBlockItem is called when production importBlockItem is entered.
func (s *BaseNevaListener) EnterImportBlockItem(ctx *ImportBlockItemContext) {}

// ExitImportBlockItem is called when production importBlockItem is exited.
func (s *BaseNevaListener) ExitImportBlockItem(ctx *ImportBlockItemContext) {}

// EnterImportDef is called when production importDef is entered.
func (s *BaseNevaListener) EnterImportDef(ctx *ImportDefContext) {}

// ExitImportDef is called when production importDef is exited.
func (s *BaseNevaListener) ExitImportDef(ctx *ImportDefContext) {}

// EnterImportAlias is called when production importAlias is entered.
func (s *BaseNevaListener) EnterImportAlias(ctx *ImportAliasContext) {}

// ExitImportAlias is called when production importAlias is exited.
func (s *BaseNevaListener) ExitImportAlias(ctx *ImportAliasContext) {}

// EnterImportPath is called when production importPath is entered.
func (s *BaseNevaListener) EnterImportPath(ctx *ImportPathContext) {}

// ExitImportPath is called when production importPath is exited.
func (s *BaseNevaListener) ExitImportPath(ctx *ImportPathContext) {}

// EnterImportPathMod is called when production importPathMod is entered.
func (s *BaseNevaListener) EnterImportPathMod(ctx *ImportPathModContext) {}

// ExitImportPathMod is called when production importPathMod is exited.
func (s *BaseNevaListener) ExitImportPathMod(ctx *ImportPathModContext) {}

// EnterImportMod is called when production importMod is entered.
func (s *BaseNevaListener) EnterImportMod(ctx *ImportModContext) {}

// ExitImportMod is called when production importMod is exited.
func (s *BaseNevaListener) ExitImportMod(ctx *ImportModContext) {}

// EnterImportModeDelim is called when production importModeDelim is entered.
func (s *BaseNevaListener) EnterImportModeDelim(ctx *ImportModeDelimContext) {}

// ExitImportModeDelim is called when production importModeDelim is exited.
func (s *BaseNevaListener) ExitImportModeDelim(ctx *ImportModeDelimContext) {}

// EnterImportPathPkg is called when production importPathPkg is entered.
func (s *BaseNevaListener) EnterImportPathPkg(ctx *ImportPathPkgContext) {}

// ExitImportPathPkg is called when production importPathPkg is exited.
func (s *BaseNevaListener) ExitImportPathPkg(ctx *ImportPathPkgContext) {}

// EnterEntityRef is called when production entityRef is entered.
func (s *BaseNevaListener) EnterEntityRef(ctx *EntityRefContext) {}

// ExitEntityRef is called when production entityRef is exited.
func (s *BaseNevaListener) ExitEntityRef(ctx *EntityRefContext) {}

// EnterLocalEntityRef is called when production localEntityRef is entered.
func (s *BaseNevaListener) EnterLocalEntityRef(ctx *LocalEntityRefContext) {}

// ExitLocalEntityRef is called when production localEntityRef is exited.
func (s *BaseNevaListener) ExitLocalEntityRef(ctx *LocalEntityRefContext) {}

// EnterImportedEntityRef is called when production importedEntityRef is entered.
func (s *BaseNevaListener) EnterImportedEntityRef(ctx *ImportedEntityRefContext) {}

// ExitImportedEntityRef is called when production importedEntityRef is exited.
func (s *BaseNevaListener) ExitImportedEntityRef(ctx *ImportedEntityRefContext) {}

// EnterPkgRef is called when production pkgRef is entered.
func (s *BaseNevaListener) EnterPkgRef(ctx *PkgRefContext) {}

// ExitPkgRef is called when production pkgRef is exited.
func (s *BaseNevaListener) ExitPkgRef(ctx *PkgRefContext) {}

// EnterEntityName is called when production entityName is entered.
func (s *BaseNevaListener) EnterEntityName(ctx *EntityNameContext) {}

// ExitEntityName is called when production entityName is exited.
func (s *BaseNevaListener) ExitEntityName(ctx *EntityNameContext) {}

// EnterTypeStmt is called when production typeStmt is entered.
func (s *BaseNevaListener) EnterTypeStmt(ctx *TypeStmtContext) {}

// ExitTypeStmt is called when production typeStmt is exited.
func (s *BaseNevaListener) ExitTypeStmt(ctx *TypeStmtContext) {}

// EnterTypeDef is called when production typeDef is entered.
func (s *BaseNevaListener) EnterTypeDef(ctx *TypeDefContext) {}

// ExitTypeDef is called when production typeDef is exited.
func (s *BaseNevaListener) ExitTypeDef(ctx *TypeDefContext) {}

// EnterTypeParams is called when production typeParams is entered.
func (s *BaseNevaListener) EnterTypeParams(ctx *TypeParamsContext) {}

// ExitTypeParams is called when production typeParams is exited.
func (s *BaseNevaListener) ExitTypeParams(ctx *TypeParamsContext) {}

// EnterTypeParamList is called when production typeParamList is entered.
func (s *BaseNevaListener) EnterTypeParamList(ctx *TypeParamListContext) {}

// ExitTypeParamList is called when production typeParamList is exited.
func (s *BaseNevaListener) ExitTypeParamList(ctx *TypeParamListContext) {}

// EnterTypeParam is called when production typeParam is entered.
func (s *BaseNevaListener) EnterTypeParam(ctx *TypeParamContext) {}

// ExitTypeParam is called when production typeParam is exited.
func (s *BaseNevaListener) ExitTypeParam(ctx *TypeParamContext) {}

// EnterTypeExpr is called when production typeExpr is entered.
func (s *BaseNevaListener) EnterTypeExpr(ctx *TypeExprContext) {}

// ExitTypeExpr is called when production typeExpr is exited.
func (s *BaseNevaListener) ExitTypeExpr(ctx *TypeExprContext) {}

// EnterTypeInstExpr is called when production typeInstExpr is entered.
func (s *BaseNevaListener) EnterTypeInstExpr(ctx *TypeInstExprContext) {}

// ExitTypeInstExpr is called when production typeInstExpr is exited.
func (s *BaseNevaListener) ExitTypeInstExpr(ctx *TypeInstExprContext) {}

// EnterTypeArgs is called when production typeArgs is entered.
func (s *BaseNevaListener) EnterTypeArgs(ctx *TypeArgsContext) {}

// ExitTypeArgs is called when production typeArgs is exited.
func (s *BaseNevaListener) ExitTypeArgs(ctx *TypeArgsContext) {}

// EnterTypeLitExpr is called when production typeLitExpr is entered.
func (s *BaseNevaListener) EnterTypeLitExpr(ctx *TypeLitExprContext) {}

// ExitTypeLitExpr is called when production typeLitExpr is exited.
func (s *BaseNevaListener) ExitTypeLitExpr(ctx *TypeLitExprContext) {}

// EnterStructTypeExpr is called when production structTypeExpr is entered.
func (s *BaseNevaListener) EnterStructTypeExpr(ctx *StructTypeExprContext) {}

// ExitStructTypeExpr is called when production structTypeExpr is exited.
func (s *BaseNevaListener) ExitStructTypeExpr(ctx *StructTypeExprContext) {}

// EnterStructFields is called when production structFields is entered.
func (s *BaseNevaListener) EnterStructFields(ctx *StructFieldsContext) {}

// ExitStructFields is called when production structFields is exited.
func (s *BaseNevaListener) ExitStructFields(ctx *StructFieldsContext) {}

// EnterStructField is called when production structField is entered.
func (s *BaseNevaListener) EnterStructField(ctx *StructFieldContext) {}

// ExitStructField is called when production structField is exited.
func (s *BaseNevaListener) ExitStructField(ctx *StructFieldContext) {}

// EnterUnionTypeExpr is called when production unionTypeExpr is entered.
func (s *BaseNevaListener) EnterUnionTypeExpr(ctx *UnionTypeExprContext) {}

// ExitUnionTypeExpr is called when production unionTypeExpr is exited.
func (s *BaseNevaListener) ExitUnionTypeExpr(ctx *UnionTypeExprContext) {}

// EnterUnionFields is called when production unionFields is entered.
func (s *BaseNevaListener) EnterUnionFields(ctx *UnionFieldsContext) {}

// ExitUnionFields is called when production unionFields is exited.
func (s *BaseNevaListener) ExitUnionFields(ctx *UnionFieldsContext) {}

// EnterUnionField is called when production unionField is entered.
func (s *BaseNevaListener) EnterUnionField(ctx *UnionFieldContext) {}

// ExitUnionField is called when production unionField is exited.
func (s *BaseNevaListener) ExitUnionField(ctx *UnionFieldContext) {}

// EnterInterfaceStmt is called when production interfaceStmt is entered.
func (s *BaseNevaListener) EnterInterfaceStmt(ctx *InterfaceStmtContext) {}

// ExitInterfaceStmt is called when production interfaceStmt is exited.
func (s *BaseNevaListener) ExitInterfaceStmt(ctx *InterfaceStmtContext) {}

// EnterInterfaceDef is called when production interfaceDef is entered.
func (s *BaseNevaListener) EnterInterfaceDef(ctx *InterfaceDefContext) {}

// ExitInterfaceDef is called when production interfaceDef is exited.
func (s *BaseNevaListener) ExitInterfaceDef(ctx *InterfaceDefContext) {}

// EnterInPortsDef is called when production inPortsDef is entered.
func (s *BaseNevaListener) EnterInPortsDef(ctx *InPortsDefContext) {}

// ExitInPortsDef is called when production inPortsDef is exited.
func (s *BaseNevaListener) ExitInPortsDef(ctx *InPortsDefContext) {}

// EnterOutPortsDef is called when production outPortsDef is entered.
func (s *BaseNevaListener) EnterOutPortsDef(ctx *OutPortsDefContext) {}

// ExitOutPortsDef is called when production outPortsDef is exited.
func (s *BaseNevaListener) ExitOutPortsDef(ctx *OutPortsDefContext) {}

// EnterPortsDef is called when production portsDef is entered.
func (s *BaseNevaListener) EnterPortsDef(ctx *PortsDefContext) {}

// ExitPortsDef is called when production portsDef is exited.
func (s *BaseNevaListener) ExitPortsDef(ctx *PortsDefContext) {}

// EnterPortDef is called when production portDef is entered.
func (s *BaseNevaListener) EnterPortDef(ctx *PortDefContext) {}

// ExitPortDef is called when production portDef is exited.
func (s *BaseNevaListener) ExitPortDef(ctx *PortDefContext) {}

// EnterSinglePortDef is called when production singlePortDef is entered.
func (s *BaseNevaListener) EnterSinglePortDef(ctx *SinglePortDefContext) {}

// ExitSinglePortDef is called when production singlePortDef is exited.
func (s *BaseNevaListener) ExitSinglePortDef(ctx *SinglePortDefContext) {}

// EnterArrayPortDef is called when production arrayPortDef is entered.
func (s *BaseNevaListener) EnterArrayPortDef(ctx *ArrayPortDefContext) {}

// ExitArrayPortDef is called when production arrayPortDef is exited.
func (s *BaseNevaListener) ExitArrayPortDef(ctx *ArrayPortDefContext) {}

// EnterConstStmt is called when production constStmt is entered.
func (s *BaseNevaListener) EnterConstStmt(ctx *ConstStmtContext) {}

// ExitConstStmt is called when production constStmt is exited.
func (s *BaseNevaListener) ExitConstStmt(ctx *ConstStmtContext) {}

// EnterConstDef is called when production constDef is entered.
func (s *BaseNevaListener) EnterConstDef(ctx *ConstDefContext) {}

// ExitConstDef is called when production constDef is exited.
func (s *BaseNevaListener) ExitConstDef(ctx *ConstDefContext) {}

// EnterConstLit is called when production constLit is entered.
func (s *BaseNevaListener) EnterConstLit(ctx *ConstLitContext) {}

// ExitConstLit is called when production constLit is exited.
func (s *BaseNevaListener) ExitConstLit(ctx *ConstLitContext) {}

// EnterBool is called when production bool is entered.
func (s *BaseNevaListener) EnterBool(ctx *BoolContext) {}

// ExitBool is called when production bool is exited.
func (s *BaseNevaListener) ExitBool(ctx *BoolContext) {}

// EnterUnionLit is called when production unionLit is entered.
func (s *BaseNevaListener) EnterUnionLit(ctx *UnionLitContext) {}

// ExitUnionLit is called when production unionLit is exited.
func (s *BaseNevaListener) ExitUnionLit(ctx *UnionLitContext) {}

// EnterListLit is called when production listLit is entered.
func (s *BaseNevaListener) EnterListLit(ctx *ListLitContext) {}

// ExitListLit is called when production listLit is exited.
func (s *BaseNevaListener) ExitListLit(ctx *ListLitContext) {}

// EnterListItems is called when production listItems is entered.
func (s *BaseNevaListener) EnterListItems(ctx *ListItemsContext) {}

// ExitListItems is called when production listItems is exited.
func (s *BaseNevaListener) ExitListItems(ctx *ListItemsContext) {}

// EnterCompositeItem is called when production compositeItem is entered.
func (s *BaseNevaListener) EnterCompositeItem(ctx *CompositeItemContext) {}

// ExitCompositeItem is called when production compositeItem is exited.
func (s *BaseNevaListener) ExitCompositeItem(ctx *CompositeItemContext) {}

// EnterStructLit is called when production structLit is entered.
func (s *BaseNevaListener) EnterStructLit(ctx *StructLitContext) {}

// ExitStructLit is called when production structLit is exited.
func (s *BaseNevaListener) ExitStructLit(ctx *StructLitContext) {}

// EnterStructValueFields is called when production structValueFields is entered.
func (s *BaseNevaListener) EnterStructValueFields(ctx *StructValueFieldsContext) {}

// ExitStructValueFields is called when production structValueFields is exited.
func (s *BaseNevaListener) ExitStructValueFields(ctx *StructValueFieldsContext) {}

// EnterStructValueField is called when production structValueField is entered.
func (s *BaseNevaListener) EnterStructValueField(ctx *StructValueFieldContext) {}

// ExitStructValueField is called when production structValueField is exited.
func (s *BaseNevaListener) ExitStructValueField(ctx *StructValueFieldContext) {}

// EnterCompStmt is called when production compStmt is entered.
func (s *BaseNevaListener) EnterCompStmt(ctx *CompStmtContext) {}

// ExitCompStmt is called when production compStmt is exited.
func (s *BaseNevaListener) ExitCompStmt(ctx *CompStmtContext) {}

// EnterCompDef is called when production compDef is entered.
func (s *BaseNevaListener) EnterCompDef(ctx *CompDefContext) {}

// ExitCompDef is called when production compDef is exited.
func (s *BaseNevaListener) ExitCompDef(ctx *CompDefContext) {}

// EnterCompBody is called when production compBody is entered.
func (s *BaseNevaListener) EnterCompBody(ctx *CompBodyContext) {}

// ExitCompBody is called when production compBody is exited.
func (s *BaseNevaListener) ExitCompBody(ctx *CompBodyContext) {}

// EnterCompNodesDef is called when production compNodesDef is entered.
func (s *BaseNevaListener) EnterCompNodesDef(ctx *CompNodesDefContext) {}

// ExitCompNodesDef is called when production compNodesDef is exited.
func (s *BaseNevaListener) ExitCompNodesDef(ctx *CompNodesDefContext) {}

// EnterCompNodesDefBody is called when production compNodesDefBody is entered.
func (s *BaseNevaListener) EnterCompNodesDefBody(ctx *CompNodesDefBodyContext) {}

// ExitCompNodesDefBody is called when production compNodesDefBody is exited.
func (s *BaseNevaListener) ExitCompNodesDefBody(ctx *CompNodesDefBodyContext) {}

// EnterCompNodeDef is called when production compNodeDef is entered.
func (s *BaseNevaListener) EnterCompNodeDef(ctx *CompNodeDefContext) {}

// ExitCompNodeDef is called when production compNodeDef is exited.
func (s *BaseNevaListener) ExitCompNodeDef(ctx *CompNodeDefContext) {}

// EnterNodeInst is called when production nodeInst is entered.
func (s *BaseNevaListener) EnterNodeInst(ctx *NodeInstContext) {}

// ExitNodeInst is called when production nodeInst is exited.
func (s *BaseNevaListener) ExitNodeInst(ctx *NodeInstContext) {}

// EnterErrGuard is called when production errGuard is entered.
func (s *BaseNevaListener) EnterErrGuard(ctx *ErrGuardContext) {}

// ExitErrGuard is called when production errGuard is exited.
func (s *BaseNevaListener) ExitErrGuard(ctx *ErrGuardContext) {}

// EnterNodeDIArgs is called when production nodeDIArgs is entered.
func (s *BaseNevaListener) EnterNodeDIArgs(ctx *NodeDIArgsContext) {}

// ExitNodeDIArgs is called when production nodeDIArgs is exited.
func (s *BaseNevaListener) ExitNodeDIArgs(ctx *NodeDIArgsContext) {}

// EnterConnDefList is called when production connDefList is entered.
func (s *BaseNevaListener) EnterConnDefList(ctx *ConnDefListContext) {}

// ExitConnDefList is called when production connDefList is exited.
func (s *BaseNevaListener) ExitConnDefList(ctx *ConnDefListContext) {}

// EnterConnDef is called when production connDef is entered.
func (s *BaseNevaListener) EnterConnDef(ctx *ConnDefContext) {}

// ExitConnDef is called when production connDef is exited.
func (s *BaseNevaListener) ExitConnDef(ctx *ConnDefContext) {}

// EnterSenderSide is called when production senderSide is entered.
func (s *BaseNevaListener) EnterSenderSide(ctx *SenderSideContext) {}

// ExitSenderSide is called when production senderSide is exited.
func (s *BaseNevaListener) ExitSenderSide(ctx *SenderSideContext) {}

// EnterMultipleSenderSide is called when production multipleSenderSide is entered.
func (s *BaseNevaListener) EnterMultipleSenderSide(ctx *MultipleSenderSideContext) {}

// ExitMultipleSenderSide is called when production multipleSenderSide is exited.
func (s *BaseNevaListener) ExitMultipleSenderSide(ctx *MultipleSenderSideContext) {}

// EnterSingleSenderSide is called when production singleSenderSide is entered.
func (s *BaseNevaListener) EnterSingleSenderSide(ctx *SingleSenderSideContext) {}

// ExitSingleSenderSide is called when production singleSenderSide is exited.
func (s *BaseNevaListener) ExitSingleSenderSide(ctx *SingleSenderSideContext) {}

// EnterSenderConstRef is called when production senderConstRef is entered.
func (s *BaseNevaListener) EnterSenderConstRef(ctx *SenderConstRefContext) {}

// ExitSenderConstRef is called when production senderConstRef is exited.
func (s *BaseNevaListener) ExitSenderConstRef(ctx *SenderConstRefContext) {}

// EnterReceiverSide is called when production receiverSide is entered.
func (s *BaseNevaListener) EnterReceiverSide(ctx *ReceiverSideContext) {}

// ExitReceiverSide is called when production receiverSide is exited.
func (s *BaseNevaListener) ExitReceiverSide(ctx *ReceiverSideContext) {}

// EnterChainedNormConn is called when production chainedNormConn is entered.
func (s *BaseNevaListener) EnterChainedNormConn(ctx *ChainedNormConnContext) {}

// ExitChainedNormConn is called when production chainedNormConn is exited.
func (s *BaseNevaListener) ExitChainedNormConn(ctx *ChainedNormConnContext) {}

// EnterPortAddr is called when production portAddr is entered.
func (s *BaseNevaListener) EnterPortAddr(ctx *PortAddrContext) {}

// ExitPortAddr is called when production portAddr is exited.
func (s *BaseNevaListener) ExitPortAddr(ctx *PortAddrContext) {}

// EnterLonelySinglePortAddr is called when production lonelySinglePortAddr is entered.
func (s *BaseNevaListener) EnterLonelySinglePortAddr(ctx *LonelySinglePortAddrContext) {}

// ExitLonelySinglePortAddr is called when production lonelySinglePortAddr is exited.
func (s *BaseNevaListener) ExitLonelySinglePortAddr(ctx *LonelySinglePortAddrContext) {}

// EnterLonelyArrPortAddr is called when production lonelyArrPortAddr is entered.
func (s *BaseNevaListener) EnterLonelyArrPortAddr(ctx *LonelyArrPortAddrContext) {}

// ExitLonelyArrPortAddr is called when production lonelyArrPortAddr is exited.
func (s *BaseNevaListener) ExitLonelyArrPortAddr(ctx *LonelyArrPortAddrContext) {}

// EnterSinglePortAddr is called when production singlePortAddr is entered.
func (s *BaseNevaListener) EnterSinglePortAddr(ctx *SinglePortAddrContext) {}

// ExitSinglePortAddr is called when production singlePortAddr is exited.
func (s *BaseNevaListener) ExitSinglePortAddr(ctx *SinglePortAddrContext) {}

// EnterArrPortAddr is called when production arrPortAddr is entered.
func (s *BaseNevaListener) EnterArrPortAddr(ctx *ArrPortAddrContext) {}

// ExitArrPortAddr is called when production arrPortAddr is exited.
func (s *BaseNevaListener) ExitArrPortAddr(ctx *ArrPortAddrContext) {}

// EnterPortAddrNode is called when production portAddrNode is entered.
func (s *BaseNevaListener) EnterPortAddrNode(ctx *PortAddrNodeContext) {}

// ExitPortAddrNode is called when production portAddrNode is exited.
func (s *BaseNevaListener) ExitPortAddrNode(ctx *PortAddrNodeContext) {}

// EnterPortAddrPort is called when production portAddrPort is entered.
func (s *BaseNevaListener) EnterPortAddrPort(ctx *PortAddrPortContext) {}

// ExitPortAddrPort is called when production portAddrPort is exited.
func (s *BaseNevaListener) ExitPortAddrPort(ctx *PortAddrPortContext) {}

// EnterPortAddrIdx is called when production portAddrIdx is entered.
func (s *BaseNevaListener) EnterPortAddrIdx(ctx *PortAddrIdxContext) {}

// ExitPortAddrIdx is called when production portAddrIdx is exited.
func (s *BaseNevaListener) ExitPortAddrIdx(ctx *PortAddrIdxContext) {}

// EnterStructSelectors is called when production structSelectors is entered.
func (s *BaseNevaListener) EnterStructSelectors(ctx *StructSelectorsContext) {}

// ExitStructSelectors is called when production structSelectors is exited.
func (s *BaseNevaListener) ExitStructSelectors(ctx *StructSelectorsContext) {}

// EnterSingleReceiverSide is called when production singleReceiverSide is entered.
func (s *BaseNevaListener) EnterSingleReceiverSide(ctx *SingleReceiverSideContext) {}

// ExitSingleReceiverSide is called when production singleReceiverSide is exited.
func (s *BaseNevaListener) ExitSingleReceiverSide(ctx *SingleReceiverSideContext) {}

// EnterMultipleReceiverSide is called when production multipleReceiverSide is entered.
func (s *BaseNevaListener) EnterMultipleReceiverSide(ctx *MultipleReceiverSideContext) {}

// ExitMultipleReceiverSide is called when production multipleReceiverSide is exited.
func (s *BaseNevaListener) ExitMultipleReceiverSide(ctx *MultipleReceiverSideContext) {}
