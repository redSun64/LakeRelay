import { createContext, useContext, useEffect, useState, type ReactNode } from "react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";

type User = {ID:string;Name:string;Email:string;Platform:number;Disabled:number;Role:string};
export let accountID = "";
const Current = createContext<User|null>(null);
async function load(path:string, method="GET", body?:unknown){
  const res=await fetch(path,{method,headers:{"Content-Type":"application/json"},body:JSON.stringify(body)});
  if(!res.ok)throw Error("请求失败，请检查账号和权限");
  return res.json();
}
function Exit(){return <form action="/auth/logout" method="post"><Button variant="outline">退出登录</Button></form>}
export function Gate({children}:{children:ReactNode}){
  const [state,set]=useState<{enabled:boolean;user?:User;empty?:boolean;error?:boolean}>();
  useEffect(()=>{
    let active=true;
    async function check(){
      const res=await fetch("/auth/me");
      if(res.ok && !res.headers.get("content-type")?.includes("json"))return {enabled:false};
      if(!res.ok)throw Error();
      const data=await res.json();
      if(data.enabled&&data.user.ID){
        accountID=data.user.ID;
        sessionStorage.removeItem("ads:admin-token");
        localStorage.removeItem("ads:admin-token");
        data.empty=!(await load("/api/workspaces")).workspaces.length;
      }
      return data;
    }
    check().then(d=>{if(active)set(d)}).catch(()=>{if(active)set({enabled:true,error:true})});
    return ()=>{active=false};
  },[]);
  if(state&&!state.enabled)return children;
  if(state?.user?.ID&&!state.empty)return <Current.Provider value={state.user}>{children}</Current.Provider>;
  return <main className="grid min-h-screen place-items-center bg-muted/40">
    <section className="grid w-full max-w-sm gap-5 rounded-xl border bg-background p-8 shadow-sm">
      <h1 className="text-xl font-semibold">Agent Data Studio</h1>
      {!state?"正在确认登录状态…":state.error?<Button onClick={()=>location.reload()}>连接失败，重试</Button>:state.empty?
        <><p>暂未加入工作空间。请将以下用户 ID 发给工作空间管理员。</p><code className="break-all text-sm">{state.user?.ID}</code><Button onClick={()=>navigator.clipboard.writeText(state.user!.ID)}>复制用户 ID</Button><Exit/></>:
        <Button asChild><a href="/auth/login">使用企业账号登录</a></Button>}
    </section>
  </main>
}
export function Account({space}:{space:string}){
  const me=useContext(Current);
  useEffect(()=>{if(me) localStorage.setItem("ads:last:"+me.ID,space)},[me,space]);
  const [members,setMembers]=useState<User[]|null>(null);
  const [users,setUsers]=useState<User[]>([]);
  const [id,setID]=useState("");
  const [role,setRole]=useState("developer");
  const [error,setError]=useState("");
  const path="/api/workspaces/"+encodeURIComponent(space)+"/members";
  async function refresh(){
    setMembers(null);
    try{
      if(me?.Platform) setUsers(await load("/api/users"));
      const res=await fetch(path);
      if(res.ok)setMembers(await res.json());
      else if(res.status!==403)throw Error();
    }catch{setError("无法加载成员信息")}
  }
  async function save(url:string,body:unknown,method="POST"){
    try{
      setError("");await load(url,method,body);setID("");
      if(url==="/api/workspaces"){location.reload();return}
      await refresh();
    }catch{setError("操作失败，请核对用户 ID、空间标识和权限")}
  }
  if(!me)return null;
  return <Dialog onOpenChange={open=>{if(open)void refresh()}}>
    <DialogTrigger asChild><Button variant="ghost" className="justify-start truncate">{me.Name||me.Email||"我的账号"}</Button></DialogTrigger>
    <DialogContent className="max-h-[85vh] overflow-y-auto">
      <DialogHeader><DialogTitle>我的账号</DialogTitle></DialogHeader>
      <div className="flex items-center justify-between"><div>{me.Name} {me.Email}<div className="text-xs text-muted-foreground">{me.ID}</div></div><Exit/></div>
      {error&&<p role="alert" className="text-destructive">{error}</p>}
      {members&&<>
        <h3 className="border-t pt-4 font-semibold">当前空间成员</h3>
        {members.map(u=><div className="flex items-center gap-3 text-sm" key={u.ID}>
          <span className="mr-auto truncate">{u.Name||u.Email||u.ID}</span>
          <select disabled={u.ID===me.ID} value={u.Role} onChange={e=>save(path,{ID:u.ID,Role:e.target.value})}><option value="admin">管理员</option><option value="developer">开发者</option></select>
          {u.ID!==me.ID&&<Button variant="outline" onClick={()=>save(path,{ID:u.ID},"DELETE")}>移除</Button>}
        </div>)}
        <form className="flex gap-2" onSubmit={e=>{e.preventDefault();void save(path,{ID:id.trim(),Role:role})}}>
          <Input aria-label="用户 ID" placeholder="输入用户 ID" required value={id} onChange={e=>setID(e.target.value)}/>
          <select value={role} onChange={e=>setRole(e.target.value)}><option value="developer">开发者</option><option value="admin">管理员</option></select><Button>添加</Button>
        </form>
      </>}
      {!!me.Platform&&<>
        <h3 className="border-t pt-4 font-semibold">平台用户</h3>
        {users.map(u=><div className="flex items-center gap-2 text-sm" key={u.ID}>
          <span className="mr-auto truncate">{u.Name} {u.Email}</span>
          {members&&u.ID!==me.ID&&<Button variant="ghost" onClick={()=>setID(u.ID)}>填入 ID</Button>}
          {!u.Platform&&<Button variant="outline" onClick={()=>save("/api/users",{ID:u.ID,Disabled:1-u.Disabled})}>{u.Disabled?"启用":"禁用"}</Button>}
        </div>)}
        <form className="grid gap-2 border-t pt-4" onSubmit={e=>{e.preventDefault();void save("/api/workspaces",Object.fromEntries(new FormData(e.currentTarget)))}}>
          <Input required name="name" placeholder="工作空间名称"/><Input required name="slug" placeholder="唯一标识，例如 team-a"/><Button>创建工作空间</Button>
        </form>
      </>}
    </DialogContent>
  </Dialog>
}
