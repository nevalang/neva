grammar Neva;

/* PARSER */

prog: (NEWLINE | COMMENT | stmt)* EOF;

stmt:
	importStmt
	| typeStmt
	| interfaceStmt
	| constStmt
	| compStmt;

// Compiler Directives
compilerDirectives: (compilerDirective NEWLINE)+;
compilerDirective: HASH IDENTIFIER compilerDirectiveArg?;
compilerDirectiveArg: LPAREN typeExpr RPAREN;

// Imports
importStmt:
	IMPORT NEWLINE* LBRACE NEWLINE*
	(importBlockItem (NEWLINE+ importBlockItem)*)? NEWLINE* RBRACE;
importBlockItem: importDef | COMMENT;
importDef: importAlias? importPath COMMENT?;
importAlias: IDENTIFIER;
importPath: (importPathMod COLON)? importPathPkg;
importPathMod: AT | importMod;
importMod: IDENTIFIER (importModeDelim IDENTIFIER)*;
importModeDelim: SLASH | DOT;
importPathPkg: IDENTIFIER (SLASH IDENTIFIER)*;

// Entity Reference
entityRef: importedEntityRef | localEntityRef;
localEntityRef: IDENTIFIER;
importedEntityRef: pkgRef DOT entityName;
pkgRef: IDENTIFIER;
entityName: IDENTIFIER;

// Types
typeStmt: PUB? TYPE typeDef;
typeDef: IDENTIFIER typeParams? typeExpr? COMMENT?;
typeParams: LT NEWLINE* typeParamList? GT;
typeParamList: typeParam (COMMA NEWLINE* typeParam)* (COMMA NEWLINE*)?;
typeParam: IDENTIFIER typeExpr? NEWLINE*;
typeExpr: typeInstExpr | typeLitExpr;
typeInstExpr: entityRef typeArgs?;
typeArgs: LT NEWLINE* typeExpr (COMMA NEWLINE* typeExpr)* COMMA? NEWLINE* GT;
typeLitExpr: structTypeExpr | unionTypeExpr;
structTypeExpr: STRUCT NEWLINE* LBRACE NEWLINE* structFields? RBRACE;
structFields: structField (NEWLINE+ structField)*;
structField: IDENTIFIER typeExpr NEWLINE*;
unionTypeExpr: UNION NEWLINE* LBRACE NEWLINE* unionFields? RBRACE;
unionFields: unionField (NEWLINE+ unionField)*;
unionField: IDENTIFIER typeExpr? NEWLINE*;

// Interfaces
interfaceStmt: PUB? INTERFACE interfaceDef;
interfaceDef: IDENTIFIER typeParams? inPortsDef outPortsDef NEWLINE*;
inPortsDef: portsDef;
outPortsDef: portsDef;
portsDef: LPAREN NEWLINE* (portDef (COMMA portDef)* (COMMA NEWLINE*)?)? RPAREN;
portDef: singlePortDef | arrayPortDef;
singlePortDef: NEWLINE* IDENTIFIER? typeExpr NEWLINE*;
arrayPortDef: NEWLINE* LBRACK IDENTIFIER RBRACK typeExpr? NEWLINE*;

// Constants
constStmt: PUB? CONST constDef;
constDef: IDENTIFIER typeExpr EQ (entityRef | constLit) NEWLINE*;
constLit:
	bool
	| (MINUS)? INT
	| (MINUS)? FLOAT
	| STRING
	| unionLit
	| listLit
	| structLit;
bool: TRUE | FALSE;
unionLit: typeInstExpr DCOLON IDENTIFIER (LPAREN constLit RPAREN)?;
listLit: LBRACK NEWLINE* listItems? RBRACK;
listItems: compositeItem NEWLINE* (COMMA NEWLINE* compositeItem NEWLINE*)* (COMMA NEWLINE*)?;
compositeItem: entityRef | constLit;
structLit: LBRACE NEWLINE* structValueFields? RBRACE;
structValueFields: structValueField (COMMA NEWLINE* structValueField)* (COMMA NEWLINE*)?;
structValueField: IDENTIFIER COLON compositeItem NEWLINE*;

// Components
compStmt: compilerDirectives? PUB? DEF compDef;
compDef: interfaceDef compBody? NEWLINE*;
compBody:
	LBRACE NEWLINE* (COMMENT NEWLINE*)* (compNodesDef NEWLINE*)? 
	(COMMENT NEWLINE*)* (connDefList NEWLINE*)? (COMMENT NEWLINE*)* RBRACE;

// Nodes
compNodesDef: compNodesDefBody NEWLINE+ DASH3;
compNodesDefBody: ((compNodeDef | COMMENT) NEWLINE*)+;
// Alias stays optional in grammar to support anonymous DI args in `{ ... }`.
// Top-level component nodes are validated in analyzer and must have explicit aliases.
// STRUCT remains a type keyword, but is also allowed as a node name.
compNodeDef: compilerDirectives? name=(IDENTIFIER | STRUCT)? nodeInst;
nodeInst: entityRef NEWLINE* typeArgs? NEWLINE* nodeDIArgs? errGuard?;
errGuard: QUEST;
nodeDIArgs: LBRACE NEWLINE* compNodesDefBody RBRACE;

// Connections
connDefList: (connDef | COMMENT) (NEWLINE* (connDef | COMMENT))*;
connDef: senderSide ARROW receiverSide;
senderSide: multipleSenderSide | singleSenderSide;
multipleSenderSide:
	LBRACK NEWLINE* singleSenderSide (COMMA NEWLINE* singleSenderSide NEWLINE*)* (COMMA NEWLINE*)? RBRACK;
singleSenderSide:
	portAddr
	| senderConstRef
	| constLit
	| structSelectors;
senderConstRef: DOLLAR entityRef;

receiverSide: singleReceiverSide | multipleReceiverSide;
chainedNormConn: connDef;
portAddr:
	singlePortAddr
	| arrPortAddr
	| lonelySinglePortAddr
	| lonelyArrPortAddr;
lonelySinglePortAddr: portAddrNode;
lonelyArrPortAddr: portAddrNode portAddrIdx;
singlePortAddr: portAddrNode? COLON portAddrPort;
arrPortAddr: portAddrNode? COLON portAddrPort portAddrIdx;
portAddrNode: IDENTIFIER | STRUCT;
portAddrPort: IDENTIFIER;
portAddrIdx: LBRACK (INT | STAR) RBRACK;
structSelectors: DOT IDENTIFIER (DOT IDENTIFIER)*;
singleReceiverSide:
	chainedNormConn
	| portAddr;
multipleReceiverSide:
	LBRACK NEWLINE* singleReceiverSide (COMMA NEWLINE* singleReceiverSide NEWLINE*)* (COMMA NEWLINE*)? RBRACK;

/* LEXER */

// Keywords
PUB: 'pub';
TYPE: 'type';
STRUCT: 'struct';
UNION: 'union';
INTERFACE: 'interface';
CONST: 'const';
DEF: 'def';
IMPORT: 'import';
TRUE: 'true';
FALSE: 'false';

// Operators and Punctuation
MINUS: '-';
SLASH: '/';
EQ: '=';
LT: '<';
GT: '>';
LPAREN: '(';
RPAREN: ')';
LBRACE: '{';
RBRACE: '}';
LBRACK: '[';
RBRACK: ']';
COMMA: ',';
COLON: ':';
DOT: '.';
QUEST: '?';
DOLLAR: '$';
AT: '@';
HASH: '#';

// Compound Operators
DCOLON: '::';
ARROW: '->';
STAR: '*';
DASH3: '---';

// Literals
IDENTIFIER: [a-zA-Z_][a-zA-Z0-9_]*;
INT: [0-9]+;
FLOAT: [0-9]* '.' [0-9]+;
STRING: '\'' .*? '\'';

// Comments and Whitespace
COMMENT: '//' ~[\r\n]*;
NEWLINE: '\r'? '\n';
WS: [ \t]+ -> skip;
