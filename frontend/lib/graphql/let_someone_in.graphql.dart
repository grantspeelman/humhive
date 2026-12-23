// GENERATED CODE - DO NOT MODIFY BY HAND
// graphql_codegen writes this from lib/graphql/*.graphql.
// ignore_for_file: type=lint
import 'dart:async';

import 'package:gql/ast.dart';
import 'package:graphql/client.dart' as graphql;

class Fragment$LettingIn {
  Fragment$LettingIn({
    required this.usersPage,
    required this.machinesPage,
    this.turnOnHTTPS,
    required this.started,
    this.joined,
    this.storePage,
    this.$__typename = 'LetSomeoneIn',
  });

  factory Fragment$LettingIn.fromJson(Map<String, dynamic> json) {
    final l$usersPage = json['usersPage'];
    final l$machinesPage = json['machinesPage'];
    final l$turnOnHTTPS = json['turnOnHTTPS'];
    final l$started = json['started'];
    final l$joined = json['joined'];
    final l$storePage = json['storePage'];
    final l$$__typename = json['__typename'];
    return Fragment$LettingIn(
      usersPage: (l$usersPage as String),
      machinesPage: (l$machinesPage as String),
      turnOnHTTPS: l$turnOnHTTPS == null
          ? null
          : Fragment$LettingIn$turnOnHTTPS.fromJson(
              (l$turnOnHTTPS as Map<String, dynamic>),
            ),
      started: (l$started as bool),
      joined: l$joined == null
          ? null
          : Fragment$LettingIn$joined.fromJson(
              (l$joined as Map<String, dynamic>),
            ),
      storePage: (l$storePage as String?),
      $__typename: (l$$__typename as String),
    );
  }

  final String usersPage;

  final String machinesPage;

  final Fragment$LettingIn$turnOnHTTPS? turnOnHTTPS;

  final bool started;

  final Fragment$LettingIn$joined? joined;

  final String? storePage;

  final String $__typename;

  Map<String, dynamic> toJson() {
    final _resultData = <String, dynamic>{};
    final l$usersPage = usersPage;
    _resultData['usersPage'] = l$usersPage;
    final l$machinesPage = machinesPage;
    _resultData['machinesPage'] = l$machinesPage;
    final l$turnOnHTTPS = turnOnHTTPS;
    _resultData['turnOnHTTPS'] = l$turnOnHTTPS?.toJson();
    final l$started = started;
    _resultData['started'] = l$started;
    final l$joined = joined;
    _resultData['joined'] = l$joined?.toJson();
    final l$storePage = storePage;
    _resultData['storePage'] = l$storePage;
    final l$$__typename = $__typename;
    _resultData['__typename'] = l$$__typename;
    return _resultData;
  }

  @override
  int get hashCode {
    final l$usersPage = usersPage;
    final l$machinesPage = machinesPage;
    final l$turnOnHTTPS = turnOnHTTPS;
    final l$started = started;
    final l$joined = joined;
    final l$storePage = storePage;
    final l$$__typename = $__typename;
    return Object.hashAll([
      l$usersPage,
      l$machinesPage,
      l$turnOnHTTPS,
      l$started,
      l$joined,
      l$storePage,
      l$$__typename,
    ]);
  }

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) {
      return true;
    }
    if (other is! Fragment$LettingIn || runtimeType != other.runtimeType) {
      return false;
    }
    final l$usersPage = usersPage;
    final lOther$usersPage = other.usersPage;
    if (l$usersPage != lOther$usersPage) {
      return false;
    }
    final l$machinesPage = machinesPage;
    final lOther$machinesPage = other.machinesPage;
    if (l$machinesPage != lOther$machinesPage) {
      return false;
    }
    final l$turnOnHTTPS = turnOnHTTPS;
    final lOther$turnOnHTTPS = other.turnOnHTTPS;
    if (l$turnOnHTTPS != lOther$turnOnHTTPS) {
      return false;
    }
    final l$started = started;
    final lOther$started = other.started;
    if (l$started != lOther$started) {
      return false;
    }
    final l$joined = joined;
    final lOther$joined = other.joined;
    if (l$joined != lOther$joined) {
      return false;
    }
    final l$storePage = storePage;
    final lOther$storePage = other.storePage;
    if (l$storePage != lOther$storePage) {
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

extension UtilityExtension$Fragment$LettingIn on Fragment$LettingIn {
  CopyWith$Fragment$LettingIn<Fragment$LettingIn> get copyWith =>
      CopyWith$Fragment$LettingIn(this, (i) => i);
}

abstract class CopyWith$Fragment$LettingIn<TRes> {
  factory CopyWith$Fragment$LettingIn(
    Fragment$LettingIn instance,
    TRes Function(Fragment$LettingIn) then,
  ) = _CopyWithImpl$Fragment$LettingIn;

  factory CopyWith$Fragment$LettingIn.stub(TRes res) =
      _CopyWithStubImpl$Fragment$LettingIn;

  TRes call({
    String? usersPage,
    String? machinesPage,
    Fragment$LettingIn$turnOnHTTPS? turnOnHTTPS,
    bool? started,
    Fragment$LettingIn$joined? joined,
    String? storePage,
    String? $__typename,
  });
  CopyWith$Fragment$LettingIn$turnOnHTTPS<TRes> get turnOnHTTPS;
  CopyWith$Fragment$LettingIn$joined<TRes> get joined;
}

class _CopyWithImpl$Fragment$LettingIn<TRes>
    implements CopyWith$Fragment$LettingIn<TRes> {
  _CopyWithImpl$Fragment$LettingIn(this._instance, this._then);

  final Fragment$LettingIn _instance;

  final TRes Function(Fragment$LettingIn) _then;

  static const _undefined = <dynamic, dynamic>{};

  TRes call({
    Object? usersPage = _undefined,
    Object? machinesPage = _undefined,
    Object? turnOnHTTPS = _undefined,
    Object? started = _undefined,
    Object? joined = _undefined,
    Object? storePage = _undefined,
    Object? $__typename = _undefined,
  }) => _then(
    Fragment$LettingIn(
      usersPage: usersPage == _undefined || usersPage == null
          ? _instance.usersPage
          : (usersPage as String),
      machinesPage: machinesPage == _undefined || machinesPage == null
          ? _instance.machinesPage
          : (machinesPage as String),
      turnOnHTTPS: turnOnHTTPS == _undefined
          ? _instance.turnOnHTTPS
          : (turnOnHTTPS as Fragment$LettingIn$turnOnHTTPS?),
      started: started == _undefined || started == null
          ? _instance.started
          : (started as bool),
      joined: joined == _undefined
          ? _instance.joined
          : (joined as Fragment$LettingIn$joined?),
      storePage: storePage == _undefined
          ? _instance.storePage
          : (storePage as String?),
      $__typename: $__typename == _undefined || $__typename == null
          ? _instance.$__typename
          : ($__typename as String),
    ),
  );

  CopyWith$Fragment$LettingIn$turnOnHTTPS<TRes> get turnOnHTTPS {
    final local$turnOnHTTPS = _instance.turnOnHTTPS;
    return local$turnOnHTTPS == null
        ? CopyWith$Fragment$LettingIn$turnOnHTTPS.stub(_then(_instance))
        : CopyWith$Fragment$LettingIn$turnOnHTTPS(
            local$turnOnHTTPS,
            (e) => call(turnOnHTTPS: e),
          );
  }

  CopyWith$Fragment$LettingIn$joined<TRes> get joined {
    final local$joined = _instance.joined;
    return local$joined == null
        ? CopyWith$Fragment$LettingIn$joined.stub(_then(_instance))
        : CopyWith$Fragment$LettingIn$joined(
            local$joined,
            (e) => call(joined: e),
          );
  }
}

class _CopyWithStubImpl$Fragment$LettingIn<TRes>
    implements CopyWith$Fragment$LettingIn<TRes> {
  _CopyWithStubImpl$Fragment$LettingIn(this._res);

  TRes _res;

  call({
    String? usersPage,
    String? machinesPage,
    Fragment$LettingIn$turnOnHTTPS? turnOnHTTPS,
    bool? started,
    Fragment$LettingIn$joined? joined,
    String? storePage,
    String? $__typename,
  }) => _res;

  CopyWith$Fragment$LettingIn$turnOnHTTPS<TRes> get turnOnHTTPS =>
      CopyWith$Fragment$LettingIn$turnOnHTTPS.stub(_res);

  CopyWith$Fragment$LettingIn$joined<TRes> get joined =>
      CopyWith$Fragment$LettingIn$joined.stub(_res);
}

const fragmentDefinitionLettingIn = FragmentDefinitionNode(
  name: NameNode(value: 'LettingIn'),
  typeCondition: TypeConditionNode(
    on: NamedTypeNode(name: NameNode(value: 'LetSomeoneIn'), isNonNull: false),
  ),
  directives: [],
  selectionSet: SelectionSetNode(
    selections: [
      FieldNode(
        name: NameNode(value: 'usersPage'),
        alias: null,
        arguments: [],
        directives: [],
        selectionSet: null,
      ),
      FieldNode(
        name: NameNode(value: 'machinesPage'),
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
        name: NameNode(value: 'started'),
        alias: null,
        arguments: [],
        directives: [],
        selectionSet: null,
      ),
      FieldNode(
        name: NameNode(value: 'joined'),
        alias: null,
        arguments: [],
        directives: [],
        selectionSet: SelectionSetNode(
          selections: [
            FieldNode(
              name: NameNode(value: 'name'),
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
        name: NameNode(value: 'storePage'),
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
);
const documentNodeFragmentLettingIn = DocumentNode(
  definitions: [fragmentDefinitionLettingIn],
);

extension ClientExtension$Fragment$LettingIn on graphql.GraphQLClient {
  void writeFragment$LettingIn({
    required Fragment$LettingIn data,
    required Map<String, dynamic> idFields,
    bool broadcast = true,
  }) => this.writeFragment(
    graphql.FragmentRequest(
      idFields: idFields,
      fragment: const graphql.Fragment(
        fragmentName: 'LettingIn',
        document: documentNodeFragmentLettingIn,
      ),
    ),
    data: data.toJson(),
    broadcast: broadcast,
  );

  Fragment$LettingIn? readFragment$LettingIn({
    required Map<String, dynamic> idFields,
    bool optimistic = true,
  }) {
    final result = this.readFragment(
      graphql.FragmentRequest(
        idFields: idFields,
        fragment: const graphql.Fragment(
          fragmentName: 'LettingIn',
          document: documentNodeFragmentLettingIn,
        ),
      ),
      optimistic: optimistic,
    );
    return result == null ? null : Fragment$LettingIn.fromJson(result);
  }
}

class Fragment$LettingIn$turnOnHTTPS {
  Fragment$LettingIn$turnOnHTTPS({
    required this.link,
    required this.oneClick,
    this.$__typename = 'TurnOnHTTPS',
  });

  factory Fragment$LettingIn$turnOnHTTPS.fromJson(Map<String, dynamic> json) {
    final l$link = json['link'];
    final l$oneClick = json['oneClick'];
    final l$$__typename = json['__typename'];
    return Fragment$LettingIn$turnOnHTTPS(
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
    if (other is! Fragment$LettingIn$turnOnHTTPS ||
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

extension UtilityExtension$Fragment$LettingIn$turnOnHTTPS
    on Fragment$LettingIn$turnOnHTTPS {
  CopyWith$Fragment$LettingIn$turnOnHTTPS<Fragment$LettingIn$turnOnHTTPS>
  get copyWith => CopyWith$Fragment$LettingIn$turnOnHTTPS(this, (i) => i);
}

abstract class CopyWith$Fragment$LettingIn$turnOnHTTPS<TRes> {
  factory CopyWith$Fragment$LettingIn$turnOnHTTPS(
    Fragment$LettingIn$turnOnHTTPS instance,
    TRes Function(Fragment$LettingIn$turnOnHTTPS) then,
  ) = _CopyWithImpl$Fragment$LettingIn$turnOnHTTPS;

  factory CopyWith$Fragment$LettingIn$turnOnHTTPS.stub(TRes res) =
      _CopyWithStubImpl$Fragment$LettingIn$turnOnHTTPS;

  TRes call({String? link, bool? oneClick, String? $__typename});
}

class _CopyWithImpl$Fragment$LettingIn$turnOnHTTPS<TRes>
    implements CopyWith$Fragment$LettingIn$turnOnHTTPS<TRes> {
  _CopyWithImpl$Fragment$LettingIn$turnOnHTTPS(this._instance, this._then);

  final Fragment$LettingIn$turnOnHTTPS _instance;

  final TRes Function(Fragment$LettingIn$turnOnHTTPS) _then;

  static const _undefined = <dynamic, dynamic>{};

  TRes call({
    Object? link = _undefined,
    Object? oneClick = _undefined,
    Object? $__typename = _undefined,
  }) => _then(
    Fragment$LettingIn$turnOnHTTPS(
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

class _CopyWithStubImpl$Fragment$LettingIn$turnOnHTTPS<TRes>
    implements CopyWith$Fragment$LettingIn$turnOnHTTPS<TRes> {
  _CopyWithStubImpl$Fragment$LettingIn$turnOnHTTPS(this._res);

  TRes _res;

  call({String? link, bool? oneClick, String? $__typename}) => _res;
}

class Fragment$LettingIn$joined {
  Fragment$LettingIn$joined({
    required this.name,
    required this.owner,
    this.$__typename = 'Device',
  });

  factory Fragment$LettingIn$joined.fromJson(Map<String, dynamic> json) {
    final l$name = json['name'];
    final l$owner = json['owner'];
    final l$$__typename = json['__typename'];
    return Fragment$LettingIn$joined(
      name: (l$name as String),
      owner: Fragment$LettingIn$joined$owner.fromJson(
        (l$owner as Map<String, dynamic>),
      ),
      $__typename: (l$$__typename as String),
    );
  }

  final String name;

  final Fragment$LettingIn$joined$owner owner;

  final String $__typename;

  Map<String, dynamic> toJson() {
    final _resultData = <String, dynamic>{};
    final l$name = name;
    _resultData['name'] = l$name;
    final l$owner = owner;
    _resultData['owner'] = l$owner.toJson();
    final l$$__typename = $__typename;
    _resultData['__typename'] = l$$__typename;
    return _resultData;
  }

  @override
  int get hashCode {
    final l$name = name;
    final l$owner = owner;
    final l$$__typename = $__typename;
    return Object.hashAll([l$name, l$owner, l$$__typename]);
  }

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) {
      return true;
    }
    if (other is! Fragment$LettingIn$joined ||
        runtimeType != other.runtimeType) {
      return false;
    }
    final l$name = name;
    final lOther$name = other.name;
    if (l$name != lOther$name) {
      return false;
    }
    final l$owner = owner;
    final lOther$owner = other.owner;
    if (l$owner != lOther$owner) {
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

extension UtilityExtension$Fragment$LettingIn$joined
    on Fragment$LettingIn$joined {
  CopyWith$Fragment$LettingIn$joined<Fragment$LettingIn$joined> get copyWith =>
      CopyWith$Fragment$LettingIn$joined(this, (i) => i);
}

abstract class CopyWith$Fragment$LettingIn$joined<TRes> {
  factory CopyWith$Fragment$LettingIn$joined(
    Fragment$LettingIn$joined instance,
    TRes Function(Fragment$LettingIn$joined) then,
  ) = _CopyWithImpl$Fragment$LettingIn$joined;

  factory CopyWith$Fragment$LettingIn$joined.stub(TRes res) =
      _CopyWithStubImpl$Fragment$LettingIn$joined;

  TRes call({
    String? name,
    Fragment$LettingIn$joined$owner? owner,
    String? $__typename,
  });
  CopyWith$Fragment$LettingIn$joined$owner<TRes> get owner;
}

class _CopyWithImpl$Fragment$LettingIn$joined<TRes>
    implements CopyWith$Fragment$LettingIn$joined<TRes> {
  _CopyWithImpl$Fragment$LettingIn$joined(this._instance, this._then);

  final Fragment$LettingIn$joined _instance;

  final TRes Function(Fragment$LettingIn$joined) _then;

  static const _undefined = <dynamic, dynamic>{};

  TRes call({
    Object? name = _undefined,
    Object? owner = _undefined,
    Object? $__typename = _undefined,
  }) => _then(
    Fragment$LettingIn$joined(
      name: name == _undefined || name == null
          ? _instance.name
          : (name as String),
      owner: owner == _undefined || owner == null
          ? _instance.owner
          : (owner as Fragment$LettingIn$joined$owner),
      $__typename: $__typename == _undefined || $__typename == null
          ? _instance.$__typename
          : ($__typename as String),
    ),
  );

  CopyWith$Fragment$LettingIn$joined$owner<TRes> get owner {
    final local$owner = _instance.owner;
    return CopyWith$Fragment$LettingIn$joined$owner(
      local$owner,
      (e) => call(owner: e),
    );
  }
}

class _CopyWithStubImpl$Fragment$LettingIn$joined<TRes>
    implements CopyWith$Fragment$LettingIn$joined<TRes> {
  _CopyWithStubImpl$Fragment$LettingIn$joined(this._res);

  TRes _res;

  call({
    String? name,
    Fragment$LettingIn$joined$owner? owner,
    String? $__typename,
  }) => _res;

  CopyWith$Fragment$LettingIn$joined$owner<TRes> get owner =>
      CopyWith$Fragment$LettingIn$joined$owner.stub(_res);
}

class Fragment$LettingIn$joined$owner {
  Fragment$LettingIn$joined$owner({
    required this.login,
    required this.name,
    this.$__typename = 'Person',
  });

  factory Fragment$LettingIn$joined$owner.fromJson(Map<String, dynamic> json) {
    final l$login = json['login'];
    final l$name = json['name'];
    final l$$__typename = json['__typename'];
    return Fragment$LettingIn$joined$owner(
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
    if (other is! Fragment$LettingIn$joined$owner ||
        runtimeType != other.runtimeType) {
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

extension UtilityExtension$Fragment$LettingIn$joined$owner
    on Fragment$LettingIn$joined$owner {
  CopyWith$Fragment$LettingIn$joined$owner<Fragment$LettingIn$joined$owner>
  get copyWith => CopyWith$Fragment$LettingIn$joined$owner(this, (i) => i);
}

abstract class CopyWith$Fragment$LettingIn$joined$owner<TRes> {
  factory CopyWith$Fragment$LettingIn$joined$owner(
    Fragment$LettingIn$joined$owner instance,
    TRes Function(Fragment$LettingIn$joined$owner) then,
  ) = _CopyWithImpl$Fragment$LettingIn$joined$owner;

  factory CopyWith$Fragment$LettingIn$joined$owner.stub(TRes res) =
      _CopyWithStubImpl$Fragment$LettingIn$joined$owner;

  TRes call({String? login, String? name, String? $__typename});
}

class _CopyWithImpl$Fragment$LettingIn$joined$owner<TRes>
    implements CopyWith$Fragment$LettingIn$joined$owner<TRes> {
  _CopyWithImpl$Fragment$LettingIn$joined$owner(this._instance, this._then);

  final Fragment$LettingIn$joined$owner _instance;

  final TRes Function(Fragment$LettingIn$joined$owner) _then;

  static const _undefined = <dynamic, dynamic>{};

  TRes call({
    Object? login = _undefined,
    Object? name = _undefined,
    Object? $__typename = _undefined,
  }) => _then(
    Fragment$LettingIn$joined$owner(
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

class _CopyWithStubImpl$Fragment$LettingIn$joined$owner<TRes>
    implements CopyWith$Fragment$LettingIn$joined$owner<TRes> {
  _CopyWithStubImpl$Fragment$LettingIn$joined$owner(this._res);

  TRes _res;

  call({String? login, String? name, String? $__typename}) => _res;
}

class Mutation$StartLettingSomeoneIn {
  Mutation$StartLettingSomeoneIn({
    required this.startLettingSomeoneIn,
    this.$__typename = 'Mutation',
  });

  factory Mutation$StartLettingSomeoneIn.fromJson(Map<String, dynamic> json) {
    final l$startLettingSomeoneIn = json['startLettingSomeoneIn'];
    final l$$__typename = json['__typename'];
    return Mutation$StartLettingSomeoneIn(
      startLettingSomeoneIn: Fragment$LettingIn.fromJson(
        (l$startLettingSomeoneIn as Map<String, dynamic>),
      ),
      $__typename: (l$$__typename as String),
    );
  }

  final Fragment$LettingIn startLettingSomeoneIn;

  final String $__typename;

  Map<String, dynamic> toJson() {
    final _resultData = <String, dynamic>{};
    final l$startLettingSomeoneIn = startLettingSomeoneIn;
    _resultData['startLettingSomeoneIn'] = l$startLettingSomeoneIn.toJson();
    final l$$__typename = $__typename;
    _resultData['__typename'] = l$$__typename;
    return _resultData;
  }

  @override
  int get hashCode {
    final l$startLettingSomeoneIn = startLettingSomeoneIn;
    final l$$__typename = $__typename;
    return Object.hashAll([l$startLettingSomeoneIn, l$$__typename]);
  }

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) {
      return true;
    }
    if (other is! Mutation$StartLettingSomeoneIn ||
        runtimeType != other.runtimeType) {
      return false;
    }
    final l$startLettingSomeoneIn = startLettingSomeoneIn;
    final lOther$startLettingSomeoneIn = other.startLettingSomeoneIn;
    if (l$startLettingSomeoneIn != lOther$startLettingSomeoneIn) {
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

extension UtilityExtension$Mutation$StartLettingSomeoneIn
    on Mutation$StartLettingSomeoneIn {
  CopyWith$Mutation$StartLettingSomeoneIn<Mutation$StartLettingSomeoneIn>
  get copyWith => CopyWith$Mutation$StartLettingSomeoneIn(this, (i) => i);
}

abstract class CopyWith$Mutation$StartLettingSomeoneIn<TRes> {
  factory CopyWith$Mutation$StartLettingSomeoneIn(
    Mutation$StartLettingSomeoneIn instance,
    TRes Function(Mutation$StartLettingSomeoneIn) then,
  ) = _CopyWithImpl$Mutation$StartLettingSomeoneIn;

  factory CopyWith$Mutation$StartLettingSomeoneIn.stub(TRes res) =
      _CopyWithStubImpl$Mutation$StartLettingSomeoneIn;

  TRes call({Fragment$LettingIn? startLettingSomeoneIn, String? $__typename});
  CopyWith$Fragment$LettingIn<TRes> get startLettingSomeoneIn;
}

class _CopyWithImpl$Mutation$StartLettingSomeoneIn<TRes>
    implements CopyWith$Mutation$StartLettingSomeoneIn<TRes> {
  _CopyWithImpl$Mutation$StartLettingSomeoneIn(this._instance, this._then);

  final Mutation$StartLettingSomeoneIn _instance;

  final TRes Function(Mutation$StartLettingSomeoneIn) _then;

  static const _undefined = <dynamic, dynamic>{};

  TRes call({
    Object? startLettingSomeoneIn = _undefined,
    Object? $__typename = _undefined,
  }) => _then(
    Mutation$StartLettingSomeoneIn(
      startLettingSomeoneIn:
          startLettingSomeoneIn == _undefined || startLettingSomeoneIn == null
          ? _instance.startLettingSomeoneIn
          : (startLettingSomeoneIn as Fragment$LettingIn),
      $__typename: $__typename == _undefined || $__typename == null
          ? _instance.$__typename
          : ($__typename as String),
    ),
  );

  CopyWith$Fragment$LettingIn<TRes> get startLettingSomeoneIn {
    final local$startLettingSomeoneIn = _instance.startLettingSomeoneIn;
    return CopyWith$Fragment$LettingIn(
      local$startLettingSomeoneIn,
      (e) => call(startLettingSomeoneIn: e),
    );
  }
}

class _CopyWithStubImpl$Mutation$StartLettingSomeoneIn<TRes>
    implements CopyWith$Mutation$StartLettingSomeoneIn<TRes> {
  _CopyWithStubImpl$Mutation$StartLettingSomeoneIn(this._res);

  TRes _res;

  call({Fragment$LettingIn? startLettingSomeoneIn, String? $__typename}) =>
      _res;

  CopyWith$Fragment$LettingIn<TRes> get startLettingSomeoneIn =>
      CopyWith$Fragment$LettingIn.stub(_res);
}

const documentNodeMutationStartLettingSomeoneIn = DocumentNode(
  definitions: [
    OperationDefinitionNode(
      type: OperationType.mutation,
      name: NameNode(value: 'StartLettingSomeoneIn'),
      variableDefinitions: [],
      directives: [],
      selectionSet: SelectionSetNode(
        selections: [
          FieldNode(
            name: NameNode(value: 'startLettingSomeoneIn'),
            alias: null,
            arguments: [],
            directives: [],
            selectionSet: SelectionSetNode(
              selections: [
                FragmentSpreadNode(
                  name: NameNode(value: 'LettingIn'),
                  directives: [],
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
    fragmentDefinitionLettingIn,
  ],
);
Mutation$StartLettingSomeoneIn _parserFn$Mutation$StartLettingSomeoneIn(
  Map<String, dynamic> data,
) => Mutation$StartLettingSomeoneIn.fromJson(data);
typedef OnMutationCompleted$Mutation$StartLettingSomeoneIn =
    FutureOr<void> Function(
      Map<String, dynamic>?,
      Mutation$StartLettingSomeoneIn?,
    );

class Options$Mutation$StartLettingSomeoneIn
    extends graphql.MutationOptions<Mutation$StartLettingSomeoneIn> {
  Options$Mutation$StartLettingSomeoneIn({
    String? operationName,
    graphql.FetchPolicy? fetchPolicy,
    graphql.ErrorPolicy? errorPolicy,
    graphql.CacheRereadPolicy? cacheRereadPolicy,
    Object? optimisticResult,
    Mutation$StartLettingSomeoneIn? typedOptimisticResult,
    graphql.Context? context,
    OnMutationCompleted$Mutation$StartLettingSomeoneIn? onCompleted,
    graphql.OnMutationUpdate<Mutation$StartLettingSomeoneIn>? update,
    graphql.OnError? onError,
  }) : onCompletedWithParsed = onCompleted,
       super(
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
                 data == null
                     ? null
                     : _parserFn$Mutation$StartLettingSomeoneIn(data),
               ),
         update: update,
         onError: onError,
         document: documentNodeMutationStartLettingSomeoneIn,
         parserFn: _parserFn$Mutation$StartLettingSomeoneIn,
       );

  final OnMutationCompleted$Mutation$StartLettingSomeoneIn?
  onCompletedWithParsed;

  @override
  List<Object?> get properties => [
    ...super.onCompleted == null
        ? super.properties
        : super.properties.where((property) => property != onCompleted),
    onCompletedWithParsed,
  ];
}

class WatchOptions$Mutation$StartLettingSomeoneIn
    extends graphql.WatchQueryOptions<Mutation$StartLettingSomeoneIn> {
  WatchOptions$Mutation$StartLettingSomeoneIn({
    String? operationName,
    graphql.FetchPolicy? fetchPolicy,
    graphql.ErrorPolicy? errorPolicy,
    graphql.CacheRereadPolicy? cacheRereadPolicy,
    Object? optimisticResult,
    Mutation$StartLettingSomeoneIn? typedOptimisticResult,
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
         document: documentNodeMutationStartLettingSomeoneIn,
         pollInterval: pollInterval,
         eagerlyFetchResults: eagerlyFetchResults,
         carryForwardDataOnException: carryForwardDataOnException,
         fetchResults: fetchResults,
         parserFn: _parserFn$Mutation$StartLettingSomeoneIn,
       );
}

extension ClientExtension$Mutation$StartLettingSomeoneIn
    on graphql.GraphQLClient {
  Future<graphql.QueryResult<Mutation$StartLettingSomeoneIn>>
  mutate$StartLettingSomeoneIn([
    Options$Mutation$StartLettingSomeoneIn? options,
  ]) async =>
      await this.mutate(options ?? Options$Mutation$StartLettingSomeoneIn());

  graphql.ObservableQuery<Mutation$StartLettingSomeoneIn>
  watchMutation$StartLettingSomeoneIn([
    WatchOptions$Mutation$StartLettingSomeoneIn? options,
  ]) => this.watchMutation(
    options ?? WatchOptions$Mutation$StartLettingSomeoneIn(),
  );
}

class Query$LetSomeoneIn {
  Query$LetSomeoneIn({required this.letSomeoneIn, this.$__typename = 'Query'});

  factory Query$LetSomeoneIn.fromJson(Map<String, dynamic> json) {
    final l$letSomeoneIn = json['letSomeoneIn'];
    final l$$__typename = json['__typename'];
    return Query$LetSomeoneIn(
      letSomeoneIn: Fragment$LettingIn.fromJson(
        (l$letSomeoneIn as Map<String, dynamic>),
      ),
      $__typename: (l$$__typename as String),
    );
  }

  final Fragment$LettingIn letSomeoneIn;

  final String $__typename;

  Map<String, dynamic> toJson() {
    final _resultData = <String, dynamic>{};
    final l$letSomeoneIn = letSomeoneIn;
    _resultData['letSomeoneIn'] = l$letSomeoneIn.toJson();
    final l$$__typename = $__typename;
    _resultData['__typename'] = l$$__typename;
    return _resultData;
  }

  @override
  int get hashCode {
    final l$letSomeoneIn = letSomeoneIn;
    final l$$__typename = $__typename;
    return Object.hashAll([l$letSomeoneIn, l$$__typename]);
  }

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) {
      return true;
    }
    if (other is! Query$LetSomeoneIn || runtimeType != other.runtimeType) {
      return false;
    }
    final l$letSomeoneIn = letSomeoneIn;
    final lOther$letSomeoneIn = other.letSomeoneIn;
    if (l$letSomeoneIn != lOther$letSomeoneIn) {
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

extension UtilityExtension$Query$LetSomeoneIn on Query$LetSomeoneIn {
  CopyWith$Query$LetSomeoneIn<Query$LetSomeoneIn> get copyWith =>
      CopyWith$Query$LetSomeoneIn(this, (i) => i);
}

abstract class CopyWith$Query$LetSomeoneIn<TRes> {
  factory CopyWith$Query$LetSomeoneIn(
    Query$LetSomeoneIn instance,
    TRes Function(Query$LetSomeoneIn) then,
  ) = _CopyWithImpl$Query$LetSomeoneIn;

  factory CopyWith$Query$LetSomeoneIn.stub(TRes res) =
      _CopyWithStubImpl$Query$LetSomeoneIn;

  TRes call({Fragment$LettingIn? letSomeoneIn, String? $__typename});
  CopyWith$Fragment$LettingIn<TRes> get letSomeoneIn;
}

class _CopyWithImpl$Query$LetSomeoneIn<TRes>
    implements CopyWith$Query$LetSomeoneIn<TRes> {
  _CopyWithImpl$Query$LetSomeoneIn(this._instance, this._then);

  final Query$LetSomeoneIn _instance;

  final TRes Function(Query$LetSomeoneIn) _then;

  static const _undefined = <dynamic, dynamic>{};

  TRes call({
    Object? letSomeoneIn = _undefined,
    Object? $__typename = _undefined,
  }) => _then(
    Query$LetSomeoneIn(
      letSomeoneIn: letSomeoneIn == _undefined || letSomeoneIn == null
          ? _instance.letSomeoneIn
          : (letSomeoneIn as Fragment$LettingIn),
      $__typename: $__typename == _undefined || $__typename == null
          ? _instance.$__typename
          : ($__typename as String),
    ),
  );

  CopyWith$Fragment$LettingIn<TRes> get letSomeoneIn {
    final local$letSomeoneIn = _instance.letSomeoneIn;
    return CopyWith$Fragment$LettingIn(
      local$letSomeoneIn,
      (e) => call(letSomeoneIn: e),
    );
  }
}

class _CopyWithStubImpl$Query$LetSomeoneIn<TRes>
    implements CopyWith$Query$LetSomeoneIn<TRes> {
  _CopyWithStubImpl$Query$LetSomeoneIn(this._res);

  TRes _res;

  call({Fragment$LettingIn? letSomeoneIn, String? $__typename}) => _res;

  CopyWith$Fragment$LettingIn<TRes> get letSomeoneIn =>
      CopyWith$Fragment$LettingIn.stub(_res);
}

const documentNodeQueryLetSomeoneIn = DocumentNode(
  definitions: [
    OperationDefinitionNode(
      type: OperationType.query,
      name: NameNode(value: 'LetSomeoneIn'),
      variableDefinitions: [],
      directives: [],
      selectionSet: SelectionSetNode(
        selections: [
          FieldNode(
            name: NameNode(value: 'letSomeoneIn'),
            alias: null,
            arguments: [],
            directives: [],
            selectionSet: SelectionSetNode(
              selections: [
                FragmentSpreadNode(
                  name: NameNode(value: 'LettingIn'),
                  directives: [],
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
    fragmentDefinitionLettingIn,
  ],
);
Query$LetSomeoneIn _parserFn$Query$LetSomeoneIn(Map<String, dynamic> data) =>
    Query$LetSomeoneIn.fromJson(data);
typedef OnQueryComplete$Query$LetSomeoneIn = FutureOr<void> Function(
  Map<String, dynamic>?,
  Query$LetSomeoneIn?,
);

class Options$Query$LetSomeoneIn
    extends graphql.QueryOptions<Query$LetSomeoneIn> {
  Options$Query$LetSomeoneIn({
    String? operationName,
    graphql.FetchPolicy? fetchPolicy,
    graphql.ErrorPolicy? errorPolicy,
    graphql.CacheRereadPolicy? cacheRereadPolicy,
    Object? optimisticResult,
    Query$LetSomeoneIn? typedOptimisticResult,
    Duration? pollInterval,
    graphql.Context? context,
    OnQueryComplete$Query$LetSomeoneIn? onComplete,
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
                 data == null ? null : _parserFn$Query$LetSomeoneIn(data),
               ),
         onError: onError,
         document: documentNodeQueryLetSomeoneIn,
         parserFn: _parserFn$Query$LetSomeoneIn,
       );

  final OnQueryComplete$Query$LetSomeoneIn? onCompleteWithParsed;

  @override
  List<Object?> get properties => [
    ...super.onComplete == null
        ? super.properties
        : super.properties.where((property) => property != onComplete),
    onCompleteWithParsed,
  ];
}

class WatchOptions$Query$LetSomeoneIn
    extends graphql.WatchQueryOptions<Query$LetSomeoneIn> {
  WatchOptions$Query$LetSomeoneIn({
    String? operationName,
    graphql.FetchPolicy? fetchPolicy,
    graphql.ErrorPolicy? errorPolicy,
    graphql.CacheRereadPolicy? cacheRereadPolicy,
    Object? optimisticResult,
    Query$LetSomeoneIn? typedOptimisticResult,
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
         document: documentNodeQueryLetSomeoneIn,
         pollInterval: pollInterval,
         eagerlyFetchResults: eagerlyFetchResults,
         carryForwardDataOnException: carryForwardDataOnException,
         fetchResults: fetchResults,
         parserFn: _parserFn$Query$LetSomeoneIn,
       );
}

class FetchMoreOptions$Query$LetSomeoneIn extends graphql.FetchMoreOptions {
  FetchMoreOptions$Query$LetSomeoneIn({
    required graphql.UpdateQuery updateQuery,
  }) : super(updateQuery: updateQuery, document: documentNodeQueryLetSomeoneIn);
}

extension ClientExtension$Query$LetSomeoneIn on graphql.GraphQLClient {
  Future<graphql.QueryResult<Query$LetSomeoneIn>> query$LetSomeoneIn([
    Options$Query$LetSomeoneIn? options,
  ]) async => await this.query(options ?? Options$Query$LetSomeoneIn());

  graphql.ObservableQuery<Query$LetSomeoneIn> watchQuery$LetSomeoneIn([
    WatchOptions$Query$LetSomeoneIn? options,
  ]) => this.watchQuery(options ?? WatchOptions$Query$LetSomeoneIn());

  void writeQuery$LetSomeoneIn({
    required Query$LetSomeoneIn data,
    bool broadcast = true,
  }) => this.writeQuery(
    graphql.Request(
      operation: graphql.Operation(document: documentNodeQueryLetSomeoneIn),
    ),
    data: data.toJson(),
    broadcast: broadcast,
  );

  Query$LetSomeoneIn? readQuery$LetSomeoneIn({bool optimistic = true}) {
    final result = this.readQuery(
      graphql.Request(
        operation: graphql.Operation(document: documentNodeQueryLetSomeoneIn),
      ),
      optimistic: optimistic,
    );
    return result == null ? null : Query$LetSomeoneIn.fromJson(result);
  }
}
