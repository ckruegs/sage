import { useState, useEffect } from "react";
import { orgService } from "../services/api";

export default function useTeams(user) {
  const [teams, setTeams] = useState([]);

  useEffect(() => {
    if (!user?.org_id || user?.org_id === "super_admin") return;
    orgService.listTeams(user?.org_id).then((data) => setTeams(data || []));
  }, [user]);

  return teams;
}
