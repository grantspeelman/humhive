// GENERATED CODE - DO NOT MODIFY BY HAND
// graphql_codegen writes this from lib/graphql/*.graphql.
// ignore_for_file: type=lint
import 'dart:async';

import 'package:gql/ast.dart';
import 'package:graphql/client.dart' as graphql;

import 'schema.graphql.dart';

class Query$Apps {
  Query$Apps({
    required this.me,
    required this.apps,
    required this.tailnet,
    this.$__typename = 'Query',
  });

  factory Query$Apps.fromJson(Map<String, dynamic> json) {
    final l$me = json['me'];
    final l$apps = json['apps'];
    final l$tailnet = json['tailnet'];
    final l$$__typename = json['__typename'];
    return Query$Apps(
      me: Query$Apps$me.fromJson((l$me as Map<String, dynamic>)),
      apps: (l$apps as List<dynamic>)
          .map((e) => Query$Apps$apps.fromJson((e as Map<String, dynamic>)))
          .toList(),
      tailnet: Query$Apps$tailnet.fromJson((l$tailnet as Map<String, dynamic>)),
      $__typename: (l$$__typename as String),
    );
  }

  final Query$Apps$me me;

  final List<Query$Apps$apps> apps;

  final Query$Apps$tailnet tailnet;

  final String $__typename;

  Map<String, dynamic> toJson() {
    final _resultData = <String, dynamic>{};
    final l$me = me;
    _resultData['me'] = l$me.toJson();
    final l$apps = apps;
    _resultData['apps'] = l$apps.map((e) => e.toJson()).toList();
    final l$tailnet = tailnet;
    _resultData['tailnet'] = l$tailnet.toJson();
    final l$$__typename = $__typename;
    _resultData['__typename'] = l$$__typename;
    return _resultData;
  }

  @override
  int get hashCode {
    final l$me = me;
    final l$apps = apps;
    final l$tailnet = tailnet;
    final l$$__typename = $__typename;
    return Object.hashAll([
      l$me,
      Object.hashAll(l$apps.map((v) => v)),
      l$tailnet,
      l$$__typename,
    ]);
  }

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) {
      return true;
    }
    if (other is! Query$Apps || runtimeType != other.runtimeType) {
      return false;
    }
    final l$me = me;
    final lOther$me = other.me;
    if (l$me != lOther$me) {
      return false;
    }
    final l$apps = apps;
    final lOther$apps = other.apps;
    if (l$apps.length != lOther$apps.length) {
      return false;
    }
    for (int i = 0; i < l$apps.length; i++) {
      final l$apps$entry = l$apps[i];
      final lOther$apps$entry = lOther$apps[i];
      if (l$apps$entry != lOther$apps$entry) {
        return false;
      }
    }
    final l$tailnet = tailnet;
    final lOther$tailnet = other.tailnet;
    if (l$tailnet != lOther$tailnet) {
      return false;
    }
    final l$$__typename = $__typename;
    final lOther$$__typename = other.$__typename;
    if (l$$__typename != lOther$$__typename) {
      return false;
    }
    return true;
  }
}

extension UtilityExtension$Query$Apps on Query$Apps {
  CopyWith$Query$Apps<Query$Apps> get copyWith =>
      CopyWith$Query$Apps(this, (i) => i);
}

abstract class CopyWith$Query$Apps<TRes> {
  factory CopyWith$Query$Apps(
    Query$Apps instance,
    TRes Function(Query$Apps) then,
  ) = _CopyWithImpl$Query$Apps;

  factory CopyWith$Query$Apps.stub(TRes res) = _CopyWithStubImpl$Query$Apps;

  TRes call({
    Query$Apps$me? me,
    List<Query$Apps$apps>? apps,
    Query$Apps$tailnet? tailnet,
    String? $__typename,
  });
  CopyWith$Query$Apps$me<TRes> get me;
  TRes apps(
    Iterable<Query$Apps$apps> Function(
      Iterable<CopyWith$Query$Apps$apps<Query$Apps$apps>>,
    )
    _fn,
  );
  CopyWith$Query$Apps$tailnet<TRes> get tailnet;
}

class _CopyWithImpl$Query$Apps<TRes> implements CopyWith$Query$Apps<TRes> {
  _CopyWithImpl$Query$Apps(this._instance, this._then);

  final Query$Apps _instance;

  final TRes Function(Query$Apps) _then;

  static const _undefined = <dynamic, dynamic>{};

  TRes call({
    Object? me = _undefined,
    Object? apps = _undefined,
    Object? tailnet = _undefined,
    Object? $__typename = _undefined,
  }) => _then(
    Query$Apps(
      me: me == _undefined || me == null ? _instance.me : (me as Query$Apps$me),
      apps: apps == _undefined || apps == null
          ? _instance.apps
          : (apps as List<Query$Apps$apps>),
      tailnet: tailnet == _undefined || tailnet == null
          ? _instance.tailnet
          : (tailnet as Query$Apps$tailnet),
      $__typename: $__typename == _undefined || $__typename == null
          ? _instance.$__typename
          : ($__typename as String),
    ),
  );

  CopyWith$Query$Apps$me<TRes> get me {
    final local$me = _instance.me;
    return CopyWith$Query$Apps$me(local$me, (e) => call(me: e));
  }

  TRes apps(
    Iterable<Query$Apps$apps> Function(
      Iterable<CopyWith$Query$Apps$apps<Query$Apps$apps>>,
    )
    _fn,
  ) => call(
    apps: _fn(_instance.apps.map((e) => CopyWith$Query$Apps$apps(e, (i) => i)))
        .toList(),
  );

  CopyWith$Query$Apps$tailnet<TRes> get tailnet {
    final local$tailnet = _instance.tailnet;
    return CopyWith$Query$Apps$tailnet(local$tailnet, (e) => call(tailnet: e));
  }
}

class _CopyWithStubImpl$Query$Apps<TRes> implements CopyWith$Query$Apps<TRes> {
  _CopyWithStubImpl$Query$Apps(this._res);

  TRes _res;

  call({
    Query$Apps$me? me,
    List<Query$Apps$apps>? apps,
    Query$Apps$tailnet? tailnet,
    String? $__typename,
  }) => _res;

  CopyWith$Query$Apps$me<TRes> get me => CopyWith$Query$Apps$me.stub(_res);

  apps(_fn) => _res;

  CopyWith$Query$Apps$tailnet<TRes> get tailnet =>
      CopyWith$Query$Apps$tailnet.stub(_res);
}

const documentNodeQueryApps = DocumentNode(
  definitions: [
    OperationDefinitionNode(
      type: OperationType.query,
      name: NameNode(value: 'Apps'),
      variableDefinitions: [],
      directives: [],
      selectionSet: SelectionSetNode(
        selections: [
          FieldNode(
            name: NameNode(value: 'me'),
            alias: null,
            arguments: [],
            directives: [],
            selectionSet: SelectionSetNode(
              selections: [
                FieldNode(
                  name: NameNode(value: 'login'),
                  alias: null,
                  arguments: [],
                  directives: [],
                  selectionSet: null,
                ),
                FieldNode(
                  name: NameNode(value: 'name'),
                  alias: null,
                  arguments: [],
                  directives: [],
                  selectionSet: null,
                ),
                FieldNode(
                  name: NameNode(value: 'admin'),
                  alias: null,
                  arguments: [],
                  directives: [],
                  selectionSet: null,
                ),
                FieldNode(
                  name: NameNode(value: '__typename'),
                  alias: null,
                  arguments: [],
                  directives: [],
                  selectionSet: null,
                ),
              ],
            ),
          ),
          FieldNode(
            name: NameNode(value: 'apps'),
            alias: null,
            arguments: [],
            directives: [],
            selectionSet: SelectionSetNode(
              selections: [
                FieldNode(
                  name: NameNode(value: 'slug'),
                  alias: null,
                  arguments: [],
                  directives: [],
                  selectionSet: null,
                ),
                FieldNode(
                  name: NameNode(value: 'name'),
                  alias: null,
                  arguments: [],
                  directives: [],
                  selectionSet: null,
                ),
                FieldNode(
                  name: NameNode(value: 'link'),
                  alias: null,
                  arguments: [],
                  directives: [],
                  selectionSet: null,
                ),
                FieldNode(
                  name: NameNode(value: 'owner'),
                  alias: null,
                  arguments: [],
                  directives: [],
                  selectionSet: SelectionSetNode(
                    selections: [
                      FieldNode(
                        name: NameNode(value: 'login'),
                        alias: null,
                        arguments: [],
                        directives: [],
                        selectionSet: null,
                      ),
                      FieldNode(
                        name: NameNode(value: 'name'),
                        alias: null,
                        arguments: [],
                        directives: [],
                        selectionSet: null,
                      ),
                      FieldNode(
                        name: NameNode(value: '__typename'),
                        alias: null,
                        arguments: [],
                        directives: [],
                        selectionSet: null,
                      ),
                    ],
                  ),
                ),
                FieldNode(
                  name: NameNode(value: 'sharing'),
                  alias: null,
                  arguments: [],
                  directives: [],
                  selectionSet: null,
                ),
                FieldNode(
                  name: NameNode(value: '__typename'),
                  alias: null,
                  arguments: [],
                  directives: [],
                  selectionSet: null,
                ),
              ],
            ),
          ),
          FieldNode(
            name: NameNode(value: 'tailnet'),
            alias: null,
            arguments: [],
            directives: [],
            selectionSet: SelectionSetNode(
              selections: [
                FieldNode(
                  name: NameNode(value: 'loginLink'),
                  alias: null,
                  arguments: [],
                  directives: [],
                  selectionSet: null,
                ),
                FieldNode(
                  name: NameNode(value: 'domain'),
                  alias: null,
                  arguments: [],
                  directives: [],
                  selectionSet: null,
                ),
                FieldNode(
                  name: NameNode(value: 'turnOnHTTPS'),
                  alias: null,
                  arguments: [],
                  directives: [],
                  selectionSet: SelectionSetNode(
                    selections: [
                      FieldNode(
                        name: NameNode(value: 'link'),
                        alias: null,
                        arguments: [],
                        directives: [],
                        selectionSet: null,
                      ),
                      FieldNode(
                        name: NameNode(value: 'oneClick'),
                        alias: null,
                        arguments: [],
                        directives: [],
                        selectionSet: null,
                      ),
                      FieldNode(
                        name: NameNode(value: '__typename'),
                        alias: null,
                        arguments: [],
                        directives: [],
                        selectionSet: null,
                      ),
                    ],
                  ),
                ),
                FieldNode(
                  name: NameNode(value: '__typename'),
                  alias: null,
                  arguments: [],
                  directives: [],
                  selectionSet: null,
                ),
              ],
            ),
          ),
          FieldNode(
            name: NameNode(value: '__typename'),
            alias: null,
            arguments: [],
            directives: [],
            selectionSet: null,
          ),
        ],
      ),
    ),
  ],
);
Query$Apps _parserFn$Query$Apps(Map<String, dynamic> data) =>
    Query$Apps.fromJson(data);
typedef OnQueryComplete$Query$Apps = FutureOr<void> Function(
  Map<String, dynamic>?,
  Query$Apps?,
);

class Options$Query$Apps extends graphql.QueryOptions<Query$Apps> {
  Options$Query$Apps({
    String? operationName,
    graphql.FetchPolicy? fetchPolicy,
    graphql.ErrorPolicy? errorPolicy,
    graphql.CacheRereadPolicy? cacheRereadPolicy,
    Object? optimisticResult,
    Query$Apps? typedOptimisticResult,
    Duration? pollInterval,
    graphql.Context? context,
    OnQueryComplete$Query$Apps? onComplete,
    graphql.OnQueryError? onError,
  }) : onCompleteWithParsed = onComplete,
       super(
         operationName: operationName,
         fetchPolicy: fetchPolicy,
         errorPolicy: errorPolicy,
         cacheRereadPolicy: cacheRereadPolicy,
         optimisticResult: optimisticResult ?? typedOptimisticResult?.toJson(),
         pollInterval: pollInterval,
         context: context,
         onComplete: onComplete == null
             ? null
             : (data) => onComplete(
                 data,
                 data == null ? null : _parserFn$Query$Apps(data),
               ),
         onError: onError,
         document: documentNodeQueryApps,
         parserFn: _parserFn$Query$Apps,
       );

  final OnQueryComplete$Query$Apps? onCompleteWithParsed;

  @override
  List<Object?> get properties => [
    ...super.onComplete == null
        ? super.properties
        : super.properties.where((property) => property != onComplete),
    onCompleteWithParsed,
  ];
}

class WatchOptions$Query$Apps extends graphql.WatchQueryOptions<Query$Apps> {
  WatchOptions$Query$Apps({
    String? operationName,
    graphql.FetchPolicy? fetchPolicy,
    graphql.ErrorPolicy? errorPolicy,
    graphql.CacheRereadPolicy? cacheRereadPolicy,
    Object? optimisticResult,
    Query$Apps? typedOptimisticResult,
    graphql.Context? context,
    Duration? pollInterval,
    bool? eagerlyFetchResults,
    bool carryForwardDataOnException = true,
    bool fetchResults = false,
  }) : super(
         operationName: operationName,
         fetchPolicy: fetchPolicy,
         errorPolicy: errorPolicy,
         cacheRereadPolicy: cacheRereadPolicy,
         optimisticResult: optimisticResult ?? typedOptimisticResult?.toJson(),
         context: context,
         document: documentNodeQueryApps,
         pollInterval: pollInterval,
         eagerlyFetchResults: eagerlyFetchResults,
         carryForwardDataOnException: carryForwardDataOnException,
         fetchResults: fetchResults,
         parserFn: _parserFn$Query$Apps,
       );
}

class FetchMoreOptions$Query$Apps extends graphql.FetchMoreOptions {
  FetchMoreOptions$Query$Apps({required graphql.UpdateQuery updateQuery})
    : super(updateQuery: updateQuery, document: documentNodeQueryApps);
}

extension ClientExtension$Query$Apps on graphql.GraphQLClient {
  Future<graphql.QueryResult<Query$Apps>> query$Apps([
    Options$Query$Apps? options,
  ]) async => await this.query(options ?? Options$Query$Apps());

  graphql.ObservableQuery<Query$Apps> watchQuery$Apps([
    WatchOptions$Query$Apps? options,
  ]) => this.watchQuery(options ?? WatchOptions$Query$Apps());

  void writeQuery$Apps({required Query$Apps data, bool broadcast = true}) =>
      this.writeQuery(
        graphql.Request(
          operation: graphql.Operation(document: documentNodeQueryApps),
        ),
        data: data.toJson(),
        broadcast: broadcast,
      );

  Query$Apps? readQuery$Apps({bool optimistic = true}) {
    final result = this.readQuery(
      graphql.Request(
        operation: graphql.Operation(document: documentNodeQueryApps),
      ),
      optimistic: optimistic,
    );
    return result == null ? null : Query$Apps.fromJson(result);
  }
}

class Query$Apps$me {
  Query$Apps$me({
    this.login,
    required this.name,
    required this.admin,
    this.$__typename = 'Me',
  });

  factory Query$Apps$me.fromJson(Map<String, dynamic> json) {
    final l$login = json['login'];
    final l$name = json['name'];
    final l$admin = json['admin'];
    final l$$__typename = json['__typename'];
    return Query$Apps$me(
      login: (l$login as String?),
      name: (l$name as String),
      admin: (l$admin as bool),
      $__typename: (l$$__typename as String),
    );
  }

  final String? login;

  final String name;

  final bool admin;

  final String $__typename;

  Map<String, dynamic> toJson() {
    final _resultData = <String, dynamic>{};
    final l$login = login;
    _resultData['login'] = l$login;
    final l$name = name;
    _resultData['name'] = l$name;
    final l$admin = admin;
    _resultData['admin'] = l$admin;
    final l$$__typename = $__typename;
    _resultData['__typename'] = l$$__typename;
    return _resultData;
  }

  @override
  int get hashCode {
    final l$login = login;
    final l$name = name;
    final l$admin = admin;
    final l$$__typename = $__typename;
    return Object.hashAll([l$login, l$name, l$admin, l$$__typename]);
  }

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) {
      return true;
    }
    if (other is! Query$Apps$me || runtimeType != other.runtimeType) {
      return false;
    }
    final l$login = login;
    final lOther$login = other.login;
    if (l$login != lOther$login) {
      return false;
    }
    final l$name = name;
    final lOther$name = other.name;
    if (l$name != lOther$name) {
      return false;
    }
    final l$admin = admin;
    final lOther$admin = other.admin;
    if (l$admin != lOther$admin) {
      return false;
    }
    final l$$__typename = $__typename;
    final lOther$$__typename = other.$__typename;
    if (l$$__typename != lOther$$__typename) {
      return false;
    }
    return true;
  }
}

extension UtilityExtension$Query$Apps$me on Query$Apps$me {
  CopyWith$Query$Apps$me<Query$Apps$me> get copyWith =>
      CopyWith$Query$Apps$me(this, (i) => i);
}

abstract class CopyWith$Query$Apps$me<TRes> {
  factory CopyWith$Query$Apps$me(
    Query$Apps$me instance,
    TRes Function(Query$Apps$me) then,
  ) = _CopyWithImpl$Query$Apps$me;

  factory CopyWith$Query$Apps$me.stub(TRes res) =
      _CopyWithStubImpl$Query$Apps$me;

  TRes call({String? login, String? name, bool? admin, String? $__typename});
}

class _CopyWithImpl$Query$Apps$me<TRes>
    implements CopyWith$Query$Apps$me<TRes> {
  _CopyWithImpl$Query$Apps$me(this._instance, this._then);

  final Query$Apps$me _instance;

  final TRes Function(Query$Apps$me) _then;

  static const _undefined = <dynamic, dynamic>{};

  TRes call({
    Object? login = _undefined,
    Object? name = _undefined,
    Object? admin = _undefined,
    Object? $__typename = _undefined,
  }) => _then(
    Query$Apps$me(
      login: login == _undefined ? _instance.login : (login as String?),
      name: name == _undefined || name == null
          ? _instance.name
          : (name as String),
      admin: admin == _undefined || admin == null
          ? _instance.admin
          : (admin as bool),
      $__typename: $__typename == _undefined || $__typename == null
          ? _instance.$__typename
          : ($__typename as String),
    ),
  );
}

class _CopyWithStubImpl$Query$Apps$me<TRes>
    implements CopyWith$Query$Apps$me<TRes> {
  _CopyWithStubImpl$Query$Apps$me(this._res);

  TRes _res;

  call({String? login, String? name, bool? admin, String? $__typename}) => _res;
}

class Query$Apps$apps {
  Query$Apps$apps({
    required this.slug,
    required this.name,
    this.link,
    this.owner,
    required this.sharing,
    this.$__typename = 'App',
  });

  factory Query$Apps$apps.fromJson(Map<String, dynamic> json) {
    final l$slug = json['slug'];
    final l$name = json['name'];
    final l$link = json['link'];
    final l$owner = json['owner'];
    final l$sharing = json['sharing'];
    final l$$__typename = json['__typename'];
    return Query$Apps$apps(
      slug: (l$slug as String),
      name: (l$name as String),
      link: (l$link as String?),
      owner: l$owner == null
          ? null
          : Query$Apps$apps$owner.fromJson((l$owner as Map<String, dynamic>)),
      sharing: fromJson$Enum$Sharing((l$sharing as String)),
      $__typename: (l$$__typename as String),
    );
  }

  final String slug;

  final String name;

  final String? link;

  final Query$Apps$apps$owner? owner;

  final Enum$Sharing sharing;

  final String $__typename;

  Map<String, dynamic> toJson() {
    final _resultData = <String, dynamic>{};
    final l$slug = slug;
    _resultData['slug'] = l$slug;
    final l$name = name;
    _resultData['name'] = l$name;
    final l$link = link;
    _resultData['link'] = l$link;
    final l$owner = owner;
    _resultData['owner'] = l$owner?.toJson();
    final l$sharing = sharing;
    _resultData['sharing'] = toJson$Enum$Sharing(l$sharing);
    final l$$__typename = $__typename;
    _resultData['__typename'] = l$$__typename;
    return _resultData;
  }

  @override
  int get hashCode {
    final l$slug = slug;
    final l$name = name;
    final l$link = link;
    final l$owner = owner;
    final l$sharing = sharing;
    final l$$__typename = $__typename;
    return Object.hashAll([
      l$slug,
      l$name,
      l$link,
      l$owner,
      l$sharing,
      l$$__typename,
    ]);
  }

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) {
      return true;
    }
    if (other is! Query$Apps$apps || runtimeType != other.runtimeType) {
      return false;
    }
    final l$slug = slug;
    final lOther$slug = other.slug;
    if (l$slug != lOther$slug) {
      return false;
    }
    final l$name = name;
    final lOther$name = other.name;
    if (l$name != lOther$name) {
      return false;
    }
    final l$link = link;
    final lOther$link = other.link;
    if (l$link != lOther$link) {
      return false;
    }
    final l$owner = owner;
    final lOther$owner = other.owner;
    if (l$owner != lOther$owner) {
      return false;
    }
    final l$sharing = sharing;
    final lOther$sharing = other.sharing;
    if (l$sharing != lOther$sharing) {
      return false;
    }
    final l$$__typename = $__typename;
    final lOther$$__typename = other.$__typename;
    if (l$$__typename != lOther$$__typename) {
      return false;
    }
    return true;
  }
}

extension UtilityExtension$Query$Apps$apps on Query$Apps$apps {
  CopyWith$Query$Apps$apps<Query$Apps$apps> get copyWith =>
      CopyWith$Query$Apps$apps(this, (i) => i);
}

abstract class CopyWith$Query$Apps$apps<TRes> {
  factory CopyWith$Query$Apps$apps(
    Query$Apps$apps instance,
    TRes Function(Query$Apps$apps) then,
  ) = _CopyWithImpl$Query$Apps$apps;

  factory CopyWith$Query$Apps$apps.stub(TRes res) =
      _CopyWithStubImpl$Query$Apps$apps;

  TRes call({
    String? slug,
    String? name,
    String? link,
    Query$Apps$apps$owner? owner,
    Enum$Sharing? sharing,
    String? $__typename,
  });
  CopyWith$Query$Apps$apps$owner<TRes> get owner;
}

class _CopyWithImpl$Query$Apps$apps<TRes>
    implements CopyWith$Query$Apps$apps<TRes> {
  _CopyWithImpl$Query$Apps$apps(this._instance, this._then);

  final Query$Apps$apps _instance;

  final TRes Function(Query$Apps$apps) _then;

  static const _undefined = <dynamic, dynamic>{};

  TRes call({
    Object? slug = _undefined,
    Object? name = _undefined,
    Object? link = _undefined,
    Object? owner = _undefined,
    Object? sharing = _undefined,
    Object? $__typename = _undefined,
  }) => _then(
    Query$Apps$apps(
      slug: slug == _undefined || slug == null
          ? _instance.slug
          : (slug as String),
      name: name == _undefined || name == null
          ? _instance.name
          : (name as String),
      link: link == _undefined ? _instance.link : (link as String?),
      owner: owner == _undefined
          ? _instance.owner
          : (owner as Query$Apps$apps$owner?),
      sharing: sharing == _undefined || sharing == null
          ? _instance.sharing
          : (sharing as Enum$Sharing),
      $__typename: $__typename == _undefined || $__typename == null
          ? _instance.$__typename
          : ($__typename as String),
    ),
  );

  CopyWith$Query$Apps$apps$owner<TRes> get owner {
    final local$owner = _instance.owner;
    return local$owner == null
        ? CopyWith$Query$Apps$apps$owner.stub(_then(_instance))
        : CopyWith$Query$Apps$apps$owner(local$owner, (e) => call(owner: e));
  }
}

class _CopyWithStubImpl$Query$Apps$apps<TRes>
    implements CopyWith$Query$Apps$apps<TRes> {
  _CopyWithStubImpl$Query$Apps$apps(this._res);

  TRes _res;

  call({
    String? slug,
    String? name,
    String? link,
    Query$Apps$apps$owner? owner,
    Enum$Sharing? sharing,
    String? $__typename,
  }) => _res;

  CopyWith$Query$Apps$apps$owner<TRes> get owner =>
      CopyWith$Query$Apps$apps$owner.stub(_res);
}

class Query$Apps$apps$owner {
  Query$Apps$apps$owner({
    required this.login,
    required this.name,
    this.$__typename = 'Person',
  });

  factory Query$Apps$apps$owner.fromJson(Map<String, dynamic> json) {
    final l$login = json['login'];
    final l$name = json['name'];
    final l$$__typename = json['__typename'];
    return Query$Apps$apps$owner(
      login: (l$login as String),
      name: (l$name as String),
      $__typename: (l$$__typename as String),
    );
  }

  final String login;

  final String name;

  final String $__typename;

  Map<String, dynamic> toJson() {
    final _resultData = <String, dynamic>{};
    final l$login = login;
    _resultData['login'] = l$login;
    final l$name = name;
    _resultData['name'] = l$name;
    final l$$__typename = $__typename;
    _resultData['__typename'] = l$$__typename;
    return _resultData;
  }

  @override
  int get hashCode {
    final l$login = login;
    final l$name = name;
    final l$$__typename = $__typename;
    return Object.hashAll([l$login, l$name, l$$__typename]);
  }

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) {
      return true;
    }
    if (other is! Query$Apps$apps$owner || runtimeType != other.runtimeType) {
      return false;
    }
    final l$login = login;
    final lOther$login = other.login;
    if (l$login != lOther$login) {
      return false;
    }
    final l$name = name;
    final lOther$name = other.name;
    if (l$name != lOther$name) {
      return false;
    }
    final l$$__typename = $__typename;
    final lOther$$__typename = other.$__typename;
    if (l$$__typename != lOther$$__typename) {
      return false;
    }
    return true;
  }
}

extension UtilityExtension$Query$Apps$apps$owner on Query$Apps$apps$owner {
  CopyWith$Query$Apps$apps$owner<Query$Apps$apps$owner> get copyWith =>
      CopyWith$Query$Apps$apps$owner(this, (i) => i);
}

abstract class CopyWith$Query$Apps$apps$owner<TRes> {
  factory CopyWith$Query$Apps$apps$owner(
    Query$Apps$apps$owner instance,
    TRes Function(Query$Apps$apps$owner) then,
  ) = _CopyWithImpl$Query$Apps$apps$owner;

  factory CopyWith$Query$Apps$apps$owner.stub(TRes res) =
      _CopyWithStubImpl$Query$Apps$apps$owner;

  TRes call({String? login, String? name, String? $__typename});
}

class _CopyWithImpl$Query$Apps$apps$owner<TRes>
    implements CopyWith$Query$Apps$apps$owner<TRes> {
  _CopyWithImpl$Query$Apps$apps$owner(this._instance, this._then);

  final Query$Apps$apps$owner _instance;

  final TRes Function(Query$Apps$apps$owner) _then;

  static const _undefined = <dynamic, dynamic>{};

  TRes call({
    Object? login = _undefined,
    Object? name = _undefined,
    Object? $__typename = _undefined,
  }) => _then(
    Query$Apps$apps$owner(
      login: login == _undefined || login == null
          ? _instance.login
          : (login as String),
      name: name == _undefined || name == null
          ? _instance.name
          : (name as String),
      $__typename: $__typename == _undefined || $__typename == null
          ? _instance.$__typename
          : ($__typename as String),
    ),
  );
}

class _CopyWithStubImpl$Query$Apps$apps$owner<TRes>
    implements CopyWith$Query$Apps$apps$owner<TRes> {
  _CopyWithStubImpl$Query$Apps$apps$owner(this._res);

  TRes _res;

  call({String? login, String? name, String? $__typename}) => _res;
}

class Query$Apps$tailnet {
  Query$Apps$tailnet({
    this.loginLink,
    this.domain,
    this.turnOnHTTPS,
    this.$__typename = 'Tailnet',
  });

  factory Query$Apps$tailnet.fromJson(Map<String, dynamic> json) {
    final l$loginLink = json['loginLink'];
    final l$domain = json['domain'];
    final l$turnOnHTTPS = json['turnOnHTTPS'];
    final l$$__typename = json['__typename'];
    return Query$Apps$tailnet(
      loginLink: (l$loginLink as String?),
      domain: (l$domain as String?),
      turnOnHTTPS: l$turnOnHTTPS == null
          ? null
          : Query$Apps$tailnet$turnOnHTTPS.fromJson(
              (l$turnOnHTTPS as Map<String, dynamic>),
            ),
      $__typename: (l$$__typename as String),
    );
  }

  final String? loginLink;

  final String? domain;

  final Query$Apps$tailnet$turnOnHTTPS? turnOnHTTPS;

  final String $__typename;

  Map<String, dynamic> toJson() {
    final _resultData = <String, dynamic>{};
    final l$loginLink = loginLink;
    _resultData['loginLink'] = l$loginLink;
    final l$domain = domain;
    _resultData['domain'] = l$domain;
    final l$turnOnHTTPS = turnOnHTTPS;
    _resultData['turnOnHTTPS'] = l$turnOnHTTPS?.toJson();
    final l$$__typename = $__typename;
    _resultData['__typename'] = l$$__typename;
    return _resultData;
  }

  @override
  int get hashCode {
    final l$loginLink = loginLink;
    final l$domain = domain;
    final l$turnOnHTTPS = turnOnHTTPS;
    final l$$__typename = $__typename;
    return Object.hashAll([
      l$loginLink,
      l$domain,
      l$turnOnHTTPS,
      l$$__typename,
    ]);
  }

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) {
      return true;
    }
    if (other is! Query$Apps$tailnet || runtimeType != other.runtimeType) {
      return false;
    }
    final l$loginLink = loginLink;
    final lOther$loginLink = other.loginLink;
    if (l$loginLink != lOther$loginLink) {
      return false;
    }
    final l$domain = domain;
    final lOther$domain = other.domain;
    if (l$domain != lOther$domain) {
      return false;
    }
    final l$turnOnHTTPS = turnOnHTTPS;
    final lOther$turnOnHTTPS = other.turnOnHTTPS;
    if (l$turnOnHTTPS != lOther$turnOnHTTPS) {
      return false;
    }
    final l$$__typename = $__typename;
    final lOther$$__typename = other.$__typename;
    if (l$$__typename != lOther$$__typename) {
      return false;
    }
    return true;
  }
}

extension UtilityExtension$Query$Apps$tailnet on Query$Apps$tailnet {
  CopyWith$Query$Apps$tailnet<Query$Apps$tailnet> get copyWith =>
      CopyWith$Query$Apps$tailnet(this, (i) => i);
}

abstract class CopyWith$Query$Apps$tailnet<TRes> {
  factory CopyWith$Query$Apps$tailnet(
    Query$Apps$tailnet instance,
    TRes Function(Query$Apps$tailnet) then,
  ) = _CopyWithImpl$Query$Apps$tailnet;

  factory CopyWith$Query$Apps$tailnet.stub(TRes res) =
      _CopyWithStubImpl$Query$Apps$tailnet;

  TRes call({
    String? loginLink,
    String? domain,
    Query$Apps$tailnet$turnOnHTTPS? turnOnHTTPS,
    String? $__typename,
  });
  CopyWith$Query$Apps$tailnet$turnOnHTTPS<TRes> get turnOnHTTPS;
}

class _CopyWithImpl$Query$Apps$tailnet<TRes>
    implements CopyWith$Query$Apps$tailnet<TRes> {
  _CopyWithImpl$Query$Apps$tailnet(this._instance, this._then);

  final Query$Apps$tailnet _instance;

  final TRes Function(Query$Apps$tailnet) _then;

  static const _undefined = <dynamic, dynamic>{};

  TRes call({
    Object? loginLink = _undefined,
    Object? domain = _undefined,
    Object? turnOnHTTPS = _undefined,
    Object? $__typename = _undefined,
  }) => _then(
    Query$Apps$tailnet(
      loginLink: loginLink == _undefined
          ? _instance.loginLink
          : (loginLink as String?),
      domain: domain == _undefined ? _instance.domain : (domain as String?),
      turnOnHTTPS: turnOnHTTPS == _undefined
          ? _instance.turnOnHTTPS
          : (turnOnHTTPS as Query$Apps$tailnet$turnOnHTTPS?),
      $__typename: $__typename == _undefined || $__typename == null
          ? _instance.$__typename
          : ($__typename as String),
    ),
  );

  CopyWith$Query$Apps$tailnet$turnOnHTTPS<TRes> get turnOnHTTPS {
    final local$turnOnHTTPS = _instance.turnOnHTTPS;
    return local$turnOnHTTPS == null
        ? CopyWith$Query$Apps$tailnet$turnOnHTTPS.stub(_then(_instance))
        : CopyWith$Query$Apps$tailnet$turnOnHTTPS(
            local$turnOnHTTPS,
            (e) => call(turnOnHTTPS: e),
          );
  }
}

class _CopyWithStubImpl$Query$Apps$tailnet<TRes>
    implements CopyWith$Query$Apps$tailnet<TRes> {
  _CopyWithStubImpl$Query$Apps$tailnet(this._res);

  TRes _res;

  call({
    String? loginLink,
    String? domain,
    Query$Apps$tailnet$turnOnHTTPS? turnOnHTTPS,
    String? $__typename,
  }) => _res;

  CopyWith$Query$Apps$tailnet$turnOnHTTPS<TRes> get turnOnHTTPS =>
      CopyWith$Query$Apps$tailnet$turnOnHTTPS.stub(_res);
}

class Query$Apps$tailnet$turnOnHTTPS {
  Query$Apps$tailnet$turnOnHTTPS({
    required this.link,
    required this.oneClick,
    this.$__typename = 'TurnOnHTTPS',
  });

  factory Query$Apps$tailnet$turnOnHTTPS.fromJson(Map<String, dynamic> json) {
    final l$link = json['link'];
    final l$oneClick = json['oneClick'];
    final l$$__typename = json['__typename'];
    return Query$Apps$tailnet$turnOnHTTPS(
      link: (l$link as String),
      oneClick: (l$oneClick as bool),
      $__typename: (l$$__typename as String),
    );
  }

  final String link;

  final bool oneClick;

  final String $__typename;

  Map<String, dynamic> toJson() {
    final _resultData = <String, dynamic>{};
    final l$link = link;
    _resultData['link'] = l$link;
    final l$oneClick = oneClick;
    _resultData['oneClick'] = l$oneClick;
    final l$$__typename = $__typename;
    _resultData['__typename'] = l$$__typename;
    return _resultData;
  }

  @override
  int get hashCode {
    final l$link = link;
    final l$oneClick = oneClick;
    final l$$__typename = $__typename;
    return Object.hashAll([l$link, l$oneClick, l$$__typename]);
  }

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) {
      return true;
    }
    if (other is! Query$Apps$tailnet$turnOnHTTPS ||
        runtimeType != other.runtimeType) {
      return false;
    }
    final l$link = link;
    final lOther$link = other.link;
    if (l$link != lOther$link) {
      return false;
    }
    final l$oneClick = oneClick;
    final lOther$oneClick = other.oneClick;
    if (l$oneClick != lOther$oneClick) {
      return false;
    }
    final l$$__typename = $__typename;
    final lOther$$__typename = other.$__typename;
    if (l$$__typename != lOther$$__typename) {
      return false;
    }
    return true;
  }
}

extension UtilityExtension$Query$Apps$tailnet$turnOnHTTPS
    on Query$Apps$tailnet$turnOnHTTPS {
  CopyWith$Query$Apps$tailnet$turnOnHTTPS<Query$Apps$tailnet$turnOnHTTPS>
  get copyWith => CopyWith$Query$Apps$tailnet$turnOnHTTPS(this, (i) => i);
}

abstract class CopyWith$Query$Apps$tailnet$turnOnHTTPS<TRes> {
  factory CopyWith$Query$Apps$tailnet$turnOnHTTPS(
    Query$Apps$tailnet$turnOnHTTPS instance,
    TRes Function(Query$Apps$tailnet$turnOnHTTPS) then,
  ) = _CopyWithImpl$Query$Apps$tailnet$turnOnHTTPS;

  factory CopyWith$Query$Apps$tailnet$turnOnHTTPS.stub(TRes res) =
      _CopyWithStubImpl$Query$Apps$tailnet$turnOnHTTPS;

  TRes call({String? link, bool? oneClick, String? $__typename});
}

class _CopyWithImpl$Query$Apps$tailnet$turnOnHTTPS<TRes>
    implements CopyWith$Query$Apps$tailnet$turnOnHTTPS<TRes> {
  _CopyWithImpl$Query$Apps$tailnet$turnOnHTTPS(this._instance, this._then);

  final Query$Apps$tailnet$turnOnHTTPS _instance;

  final TRes Function(Query$Apps$tailnet$turnOnHTTPS) _then;

  static const _undefined = <dynamic, dynamic>{};

  TRes call({
    Object? link = _undefined,
    Object? oneClick = _undefined,
    Object? $__typename = _undefined,
  }) => _then(
    Query$Apps$tailnet$turnOnHTTPS(
      link: link == _undefined || link == null
          ? _instance.link
          : (link as String),
      oneClick: oneClick == _undefined || oneClick == null
          ? _instance.oneClick
          : (oneClick as bool),
      $__typename: $__typename == _undefined || $__typename == null
          ? _instance.$__typename
          : ($__typename as String),
    ),
  );
}

class _CopyWithStubImpl$Query$Apps$tailnet$turnOnHTTPS<TRes>
    implements CopyWith$Query$Apps$tailnet$turnOnHTTPS<TRes> {
  _CopyWithStubImpl$Query$Apps$tailnet$turnOnHTTPS(this._res);

  TRes _res;

  call({String? link, bool? oneClick, String? $__typename}) => _res;
}
