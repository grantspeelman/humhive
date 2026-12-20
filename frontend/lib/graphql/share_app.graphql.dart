// GENERATED CODE - DO NOT MODIFY BY HAND
// graphql_codegen writes this from lib/graphql/*.graphql.
// ignore_for_file: type=lint
import 'dart:async';

import 'package:gql/ast.dart';
import 'package:graphql/client.dart' as graphql;

import 'schema.graphql.dart';

class Variables$Mutation$ShareApp {
  factory Variables$Mutation$ShareApp({
    required String slug,
    required Enum$Sharing sharing,
  }) => Variables$Mutation$ShareApp._({r'slug': slug, r'sharing': sharing});

  Variables$Mutation$ShareApp._(this._$data);

  factory Variables$Mutation$ShareApp.fromJson(Map<String, dynamic> data) {
    final result$data = <String, dynamic>{};
    final l$slug = data['slug'];
    result$data['slug'] = (l$slug as String);
    final l$sharing = data['sharing'];
    result$data['sharing'] = fromJson$Enum$Sharing((l$sharing as String));
    return Variables$Mutation$ShareApp._(result$data);
  }

  Map<String, dynamic> _$data;

  String get slug => (_$data['slug'] as String);

  Enum$Sharing get sharing => (_$data['sharing'] as Enum$Sharing);

  Map<String, dynamic> toJson() {
    final result$data = <String, dynamic>{};
    final l$slug = slug;
    result$data['slug'] = l$slug;
    final l$sharing = sharing;
    result$data['sharing'] = toJson$Enum$Sharing(l$sharing);
    return result$data;
  }

  CopyWith$Variables$Mutation$ShareApp<Variables$Mutation$ShareApp>
  get copyWith => CopyWith$Variables$Mutation$ShareApp(this, (i) => i);

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) {
      return true;
    }
    if (other is! Variables$Mutation$ShareApp ||
        runtimeType != other.runtimeType) {
      return false;
    }
    final l$slug = slug;
    final lOther$slug = other.slug;
    if (l$slug != lOther$slug) {
      return false;
    }
    final l$sharing = sharing;
    final lOther$sharing = other.sharing;
    if (l$sharing != lOther$sharing) {
      return false;
    }
    return true;
  }

  @override
  int get hashCode {
    final l$slug = slug;
    final l$sharing = sharing;
    return Object.hashAll([l$slug, l$sharing]);
  }
}

abstract class CopyWith$Variables$Mutation$ShareApp<TRes> {
  factory CopyWith$Variables$Mutation$ShareApp(
    Variables$Mutation$ShareApp instance,
    TRes Function(Variables$Mutation$ShareApp) then,
  ) = _CopyWithImpl$Variables$Mutation$ShareApp;

  factory CopyWith$Variables$Mutation$ShareApp.stub(TRes res) =
      _CopyWithStubImpl$Variables$Mutation$ShareApp;

  TRes call({String? slug, Enum$Sharing? sharing});
}

class _CopyWithImpl$Variables$Mutation$ShareApp<TRes>
    implements CopyWith$Variables$Mutation$ShareApp<TRes> {
  _CopyWithImpl$Variables$Mutation$ShareApp(this._instance, this._then);

  final Variables$Mutation$ShareApp _instance;

  final TRes Function(Variables$Mutation$ShareApp) _then;

  static const _undefined = <dynamic, dynamic>{};

  TRes call({Object? slug = _undefined, Object? sharing = _undefined}) => _then(
    Variables$Mutation$ShareApp._({
      ..._instance._$data,
      if (slug != _undefined && slug != null) 'slug': (slug as String),
      if (sharing != _undefined && sharing != null)
        'sharing': (sharing as Enum$Sharing),
    }),
  );
}

class _CopyWithStubImpl$Variables$Mutation$ShareApp<TRes>
    implements CopyWith$Variables$Mutation$ShareApp<TRes> {
  _CopyWithStubImpl$Variables$Mutation$ShareApp(this._res);

  TRes _res;

  call({String? slug, Enum$Sharing? sharing}) => _res;
}

class Mutation$ShareApp {
  Mutation$ShareApp({required this.shareApp, this.$__typename = 'Mutation'});

  factory Mutation$ShareApp.fromJson(Map<String, dynamic> json) {
    final l$shareApp = json['shareApp'];
    final l$$__typename = json['__typename'];
    return Mutation$ShareApp(
      shareApp: Mutation$ShareApp$shareApp.fromJson(
        (l$shareApp as Map<String, dynamic>),
      ),
      $__typename: (l$$__typename as String),
    );
  }

  final Mutation$ShareApp$shareApp shareApp;

  final String $__typename;

  Map<String, dynamic> toJson() {
    final _resultData = <String, dynamic>{};
    final l$shareApp = shareApp;
    _resultData['shareApp'] = l$shareApp.toJson();
    final l$$__typename = $__typename;
    _resultData['__typename'] = l$$__typename;
    return _resultData;
  }

  @override
  int get hashCode {
    final l$shareApp = shareApp;
    final l$$__typename = $__typename;
    return Object.hashAll([l$shareApp, l$$__typename]);
  }

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) {
      return true;
    }
    if (other is! Mutation$ShareApp || runtimeType != other.runtimeType) {
      return false;
    }
    final l$shareApp = shareApp;
    final lOther$shareApp = other.shareApp;
    if (l$shareApp != lOther$shareApp) {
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

extension UtilityExtension$Mutation$ShareApp on Mutation$ShareApp {
  CopyWith$Mutation$ShareApp<Mutation$ShareApp> get copyWith =>
      CopyWith$Mutation$ShareApp(this, (i) => i);
}

abstract class CopyWith$Mutation$ShareApp<TRes> {
  factory CopyWith$Mutation$ShareApp(
    Mutation$ShareApp instance,
    TRes Function(Mutation$ShareApp) then,
  ) = _CopyWithImpl$Mutation$ShareApp;

  factory CopyWith$Mutation$ShareApp.stub(TRes res) =
      _CopyWithStubImpl$Mutation$ShareApp;

  TRes call({Mutation$ShareApp$shareApp? shareApp, String? $__typename});
  CopyWith$Mutation$ShareApp$shareApp<TRes> get shareApp;
}

class _CopyWithImpl$Mutation$ShareApp<TRes>
    implements CopyWith$Mutation$ShareApp<TRes> {
  _CopyWithImpl$Mutation$ShareApp(this._instance, this._then);

  final Mutation$ShareApp _instance;

  final TRes Function(Mutation$ShareApp) _then;

  static const _undefined = <dynamic, dynamic>{};

  TRes call({
    Object? shareApp = _undefined,
    Object? $__typename = _undefined,
  }) => _then(
    Mutation$ShareApp(
      shareApp: shareApp == _undefined || shareApp == null
          ? _instance.shareApp
          : (shareApp as Mutation$ShareApp$shareApp),
      $__typename: $__typename == _undefined || $__typename == null
          ? _instance.$__typename
          : ($__typename as String),
    ),
  );

  CopyWith$Mutation$ShareApp$shareApp<TRes> get shareApp {
    final local$shareApp = _instance.shareApp;
    return CopyWith$Mutation$ShareApp$shareApp(
      local$shareApp,
      (e) => call(shareApp: e),
    );
  }
}

class _CopyWithStubImpl$Mutation$ShareApp<TRes>
    implements CopyWith$Mutation$ShareApp<TRes> {
  _CopyWithStubImpl$Mutation$ShareApp(this._res);

  TRes _res;

  call({Mutation$ShareApp$shareApp? shareApp, String? $__typename}) => _res;

  CopyWith$Mutation$ShareApp$shareApp<TRes> get shareApp =>
      CopyWith$Mutation$ShareApp$shareApp.stub(_res);
}

const documentNodeMutationShareApp = DocumentNode(
  definitions: [
    OperationDefinitionNode(
      type: OperationType.mutation,
      name: NameNode(value: 'ShareApp'),
      variableDefinitions: [
        VariableDefinitionNode(
          variable: VariableNode(name: NameNode(value: 'slug')),
          type: NamedTypeNode(name: NameNode(value: 'String'), isNonNull: true),
          defaultValue: DefaultValueNode(value: null),
          directives: [],
        ),
        VariableDefinitionNode(
          variable: VariableNode(name: NameNode(value: 'sharing')),
          type: NamedTypeNode(
            name: NameNode(value: 'Sharing'),
            isNonNull: true,
          ),
          defaultValue: DefaultValueNode(value: null),
          directives: [],
        ),
      ],
      directives: [],
      selectionSet: SelectionSetNode(
        selections: [
          FieldNode(
            name: NameNode(value: 'shareApp'),
            alias: null,
            arguments: [
              ArgumentNode(
                name: NameNode(value: 'slug'),
                value: VariableNode(name: NameNode(value: 'slug')),
              ),
              ArgumentNode(
                name: NameNode(value: 'with'),
                value: VariableNode(name: NameNode(value: 'sharing')),
              ),
            ],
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
Mutation$ShareApp _parserFn$Mutation$ShareApp(Map<String, dynamic> data) =>
    Mutation$ShareApp.fromJson(data);
typedef OnMutationCompleted$Mutation$ShareApp = FutureOr<void> Function(
  Map<String, dynamic>?,
  Mutation$ShareApp?,
);

class Options$Mutation$ShareApp
    extends graphql.MutationOptions<Mutation$ShareApp> {
  Options$Mutation$ShareApp({
    String? operationName,
    required Variables$Mutation$ShareApp variables,
    graphql.FetchPolicy? fetchPolicy,
    graphql.ErrorPolicy? errorPolicy,
    graphql.CacheRereadPolicy? cacheRereadPolicy,
    Object? optimisticResult,
    Mutation$ShareApp? typedOptimisticResult,
    graphql.Context? context,
    OnMutationCompleted$Mutation$ShareApp? onCompleted,
    graphql.OnMutationUpdate<Mutation$ShareApp>? update,
    graphql.OnError? onError,
  }) : onCompletedWithParsed = onCompleted,
       super(
         variables: variables.toJson(),
         operationName: operationName,
         fetchPolicy: fetchPolicy,
         errorPolicy: errorPolicy,
         cacheRereadPolicy: cacheRereadPolicy,
         optimisticResult: optimisticResult ?? typedOptimisticResult?.toJson(),
         context: context,
         onCompleted: onCompleted == null
             ? null
             : (data) => onCompleted(
                 data,
                 data == null ? null : _parserFn$Mutation$ShareApp(data),
               ),
         update: update,
         onError: onError,
         document: documentNodeMutationShareApp,
         parserFn: _parserFn$Mutation$ShareApp,
       );

  final OnMutationCompleted$Mutation$ShareApp? onCompletedWithParsed;

  @override
  List<Object?> get properties => [
    ...super.onCompleted == null
        ? super.properties
        : super.properties.where((property) => property != onCompleted),
    onCompletedWithParsed,
  ];
}

class WatchOptions$Mutation$ShareApp
    extends graphql.WatchQueryOptions<Mutation$ShareApp> {
  WatchOptions$Mutation$ShareApp({
    String? operationName,
    required Variables$Mutation$ShareApp variables,
    graphql.FetchPolicy? fetchPolicy,
    graphql.ErrorPolicy? errorPolicy,
    graphql.CacheRereadPolicy? cacheRereadPolicy,
    Object? optimisticResult,
    Mutation$ShareApp? typedOptimisticResult,
    graphql.Context? context,
    Duration? pollInterval,
    bool? eagerlyFetchResults,
    bool carryForwardDataOnException = true,
    bool fetchResults = false,
  }) : super(
         variables: variables.toJson(),
         operationName: operationName,
         fetchPolicy: fetchPolicy,
         errorPolicy: errorPolicy,
         cacheRereadPolicy: cacheRereadPolicy,
         optimisticResult: optimisticResult ?? typedOptimisticResult?.toJson(),
         context: context,
         document: documentNodeMutationShareApp,
         pollInterval: pollInterval,
         eagerlyFetchResults: eagerlyFetchResults,
         carryForwardDataOnException: carryForwardDataOnException,
         fetchResults: fetchResults,
         parserFn: _parserFn$Mutation$ShareApp,
       );
}

extension ClientExtension$Mutation$ShareApp on graphql.GraphQLClient {
  Future<graphql.QueryResult<Mutation$ShareApp>> mutate$ShareApp(
    Options$Mutation$ShareApp options,
  ) async => await this.mutate(options);

  graphql.ObservableQuery<Mutation$ShareApp> watchMutation$ShareApp(
    WatchOptions$Mutation$ShareApp options,
  ) => this.watchMutation(options);
}

class Mutation$ShareApp$shareApp {
  Mutation$ShareApp$shareApp({
    required this.slug,
    required this.sharing,
    this.$__typename = 'App',
  });

  factory Mutation$ShareApp$shareApp.fromJson(Map<String, dynamic> json) {
    final l$slug = json['slug'];
    final l$sharing = json['sharing'];
    final l$$__typename = json['__typename'];
    return Mutation$ShareApp$shareApp(
      slug: (l$slug as String),
      sharing: fromJson$Enum$Sharing((l$sharing as String)),
      $__typename: (l$$__typename as String),
    );
  }

  final String slug;

  final Enum$Sharing sharing;

  final String $__typename;

  Map<String, dynamic> toJson() {
    final _resultData = <String, dynamic>{};
    final l$slug = slug;
    _resultData['slug'] = l$slug;
    final l$sharing = sharing;
    _resultData['sharing'] = toJson$Enum$Sharing(l$sharing);
    final l$$__typename = $__typename;
    _resultData['__typename'] = l$$__typename;
    return _resultData;
  }

  @override
  int get hashCode {
    final l$slug = slug;
    final l$sharing = sharing;
    final l$$__typename = $__typename;
    return Object.hashAll([l$slug, l$sharing, l$$__typename]);
  }

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) {
      return true;
    }
    if (other is! Mutation$ShareApp$shareApp ||
        runtimeType != other.runtimeType) {
      return false;
    }
    final l$slug = slug;
    final lOther$slug = other.slug;
    if (l$slug != lOther$slug) {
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

extension UtilityExtension$Mutation$ShareApp$shareApp
    on Mutation$ShareApp$shareApp {
  CopyWith$Mutation$ShareApp$shareApp<Mutation$ShareApp$shareApp>
  get copyWith => CopyWith$Mutation$ShareApp$shareApp(this, (i) => i);
}

abstract class CopyWith$Mutation$ShareApp$shareApp<TRes> {
  factory CopyWith$Mutation$ShareApp$shareApp(
    Mutation$ShareApp$shareApp instance,
    TRes Function(Mutation$ShareApp$shareApp) then,
  ) = _CopyWithImpl$Mutation$ShareApp$shareApp;

  factory CopyWith$Mutation$ShareApp$shareApp.stub(TRes res) =
      _CopyWithStubImpl$Mutation$ShareApp$shareApp;

  TRes call({String? slug, Enum$Sharing? sharing, String? $__typename});
}

class _CopyWithImpl$Mutation$ShareApp$shareApp<TRes>
    implements CopyWith$Mutation$ShareApp$shareApp<TRes> {
  _CopyWithImpl$Mutation$ShareApp$shareApp(this._instance, this._then);

  final Mutation$ShareApp$shareApp _instance;

  final TRes Function(Mutation$ShareApp$shareApp) _then;

  static const _undefined = <dynamic, dynamic>{};

  TRes call({
    Object? slug = _undefined,
    Object? sharing = _undefined,
    Object? $__typename = _undefined,
  }) => _then(
    Mutation$ShareApp$shareApp(
      slug: slug == _undefined || slug == null
          ? _instance.slug
          : (slug as String),
      sharing: sharing == _undefined || sharing == null
          ? _instance.sharing
          : (sharing as Enum$Sharing),
      $__typename: $__typename == _undefined || $__typename == null
          ? _instance.$__typename
          : ($__typename as String),
    ),
  );
}

class _CopyWithStubImpl$Mutation$ShareApp$shareApp<TRes>
    implements CopyWith$Mutation$ShareApp$shareApp<TRes> {
  _CopyWithStubImpl$Mutation$ShareApp$shareApp(this._res);

  TRes _res;

  call({String? slug, Enum$Sharing? sharing, String? $__typename}) => _res;
}
